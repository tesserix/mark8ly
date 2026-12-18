// Package simulator implements provider-shaped, network-isolated development
// fixtures. It does not contact carriers, book postage or prove sandbox support.
package simulator

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Transport struct {
	mu                 sync.Mutex
	cancelled          string
	Provider, Scenario string
	Now                func() time.Time
}

func ValidScenario(s string) bool {
	switch s {
	case "happy", "rate-limit", "unauthorized", "invalid-address", "unserviceable", "provider-error", "cancel-denied", "warehouse-missing", "duplicate-pickup", "exception", "delivered":
		return true
	}
	return false
}

func New(provider, scenario string) (*Transport, error) {
	if provider != "shipengine" && provider != "delhivery" && provider != "shiprocket" {
		return nil, errors.New("simulation: unsupported provider")
	}
	if !ValidScenario(scenario) {
		return nil, errors.New("simulation: unsupported scenario")
	}
	return &Transport{Provider: provider, Scenario: scenario, Now: time.Now}, nil
}

func (t *Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "simulation."+t.Provider+".invalid" {
		return nil, errors.New("simulation: external network access refused")
	}
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	if r.Body != nil {
		defer r.Body.Close()
	}
	if strings.HasPrefix(r.URL.Path, "/v2/downloads/") || strings.HasPrefix(r.URL.Path, "/simulation-labels/") {
		return rawResponse(r, 200, "application/pdf", LabelPDF()), nil
	}
	if t.Scenario == "rate-limit" {
		response := t.failure(r, 429, "rate_limit_exceeded", "Simulation: provider rate limit reached")
		response.Header.Set("Retry-After", "60")
		return response, nil
	}
	if t.Scenario == "provider-error" {
		return t.failure(r, 503, "service_unavailable", "Simulation: carrier temporarily unavailable"), nil
	}
	if t.Provider == "shiprocket" {
		t.mu.Lock()
		defer t.mu.Unlock()
		return t.shiprocket(r), nil
	}
	auth := r.Header.Get("API-Key")
	if t.Provider == "delhivery" {
		auth = strings.TrimPrefix(r.Header.Get("Authorization"), "Token ")
	}
	if t.Scenario == "unauthorized" || !strings.HasPrefix(auth, "TEST_simulation") {
		return t.failure(r, 401, "unauthorized", "Simulation: invalid API token"), nil
	}
	if t.Provider == "shipengine" {
		return t.shipengine(r), nil
	}
	return t.delhivery(r), nil
}

func rawResponse(r *http.Request, status int, contentType string, data []byte) *http.Response {
	return &http.Response{StatusCode: status, Status: fmt.Sprintf("%d %s", status, http.StatusText(status)), Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(bytes.NewReader(data)), ContentLength: int64(len(data)), Request: r}
}
func jsonResponse(r *http.Request, status int, data any) *http.Response {
	body, _ := json.Marshal(data)
	return rawResponse(r, status, "application/json", body)
}
func (t *Transport) failure(r *http.Request, status int, code, message string) *http.Response {
	if t.Provider == "shipengine" {
		return jsonResponse(r, status, map[string]any{"errors": []any{map[string]string{"error_source": "shipengine", "error_type": "validation", "error_code": code, "message": message}}})
	}
	return jsonResponse(r, status, map[string]any{"detail": message})
}
func readJSON(r *http.Request, out any) bool {
	return strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") && r.Body != nil && json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(out) == nil
}

// IDs contain their creation time, so Lambda cold starts do not reset tracking.
func TrackingNumber(created time.Time, request []byte) string {
	sum := sha256.Sum256(request)
	return fmt.Sprintf("M8SIM-%d-%s", created.Unix(), hex.EncodeToString(sum[:6]))
}
func TrackingStatus(tracking string, now time.Time) string {
	parts := strings.Split(tracking, "-")
	if len(parts) != 3 || parts[0] != "M8SIM" || len(parts[2]) != 12 {
		return "unknown"
	}
	if _, err := hex.DecodeString(parts[2]); err != nil {
		return "unknown"
	}
	unix, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "unknown"
	}
	age := now.Sub(time.Unix(unix, 0))
	switch {
	case age < 0:
		return "unknown"
	case age < time.Minute:
		return "pending"
	case age < 2*time.Minute:
		return "in_transit"
	case age < 3*time.Minute:
		return "out_for_delivery"
	default:
		return "delivered"
	}
}
func (t *Transport) trackingStatus(tracking string) string {
	status := TrackingStatus(tracking, t.Now())
	if status != "unknown" && (t.Scenario == "exception" || t.Scenario == "delivered") {
		return t.Scenario
	}
	return status
}
