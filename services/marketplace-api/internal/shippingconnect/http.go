package shippingconnect

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Connector interface {
	Connect(context.Context, Input) Output
}
type Remote struct {
	url    string
	client *http.Client
}

func NewRemote(raw string, transport http.RoundTripper) (*Remote, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".lambda-url.ap-south-1.on.aws") || u.Port() != "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "/" && u.Path != "") {
		return nil, errors.New("invalid provisioning endpoint")
	}
	return &Remote{url: strings.TrimSuffix(raw, "/") + "/connect", client: &http.Client{Transport: transport, Timeout: 24 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (r *Remote) Connect(ctx context.Context, in Input) Output {
	data, err := json.Marshal(in)
	if err != nil {
		return Output{Error: "provisioner_unavailable"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(data))
	if err != nil {
		return Output{Error: "provisioner_unavailable"}
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := r.client.Do(req)
	if err != nil {
		return Output{Error: "provisioner_unavailable"}
	}
	defer res.Body.Close()
	var out Output
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&out) != nil {
		return Output{Error: "provisioner_unavailable"}
	}
	// Only closed codes cross back into the application, even if a downstream service misbehaves.
	if out.Error != "" {
		switch out.Error {
		case "invalid_request", "invalid_grant", "grant_unavailable", "verification_failed", "storage_failed", "already_connected", "credential_store_unavailable", "credential_unavailable", "reconciliation_required", "key_rejected", "provider_unavailable":
			return Output{Error: out.Error}
		case "address_mismatch":
			return Output{Error: out.Error, Fields: knownFields(out.Fields)}
		default:
			return Output{Error: "provisioner_unavailable"}
		}
	}
	if out.Status != "verified" && out.Status != "ready" {
		return Output{Error: "provisioner_unavailable"}
	}
	return out
}

// Handler has no request logger, payload tracing, or detailed panic response.
func Handler(connector Connector) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })
	mux.HandleFunc("POST /connect", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "application/json")
		var in Input
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&in) != nil || decoder.Decode(&struct{}{}) != io.EOF {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":"invalid_request"}`))
			return
		}
		out := connector.Connect(r.Context(), in)
		_ = json.NewEncoder(w).Encode(out)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				w.WriteHeader(500)
			}
		}()
		mux.ServeHTTP(w, r)
	})
}

// knownFields passes only the five address field names back, whatever the provisioner sent.
func knownFields(in []string) []string {
	var out []string
	for _, f := range in {
		switch f {
		case "address", "suburb", "state", "postcode", "country":
			out = append(out, f)
		}
	}
	return out
}
