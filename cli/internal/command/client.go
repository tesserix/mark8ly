package command

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type client struct {
	base, token string
	http        *http.Client
}

func origin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return "", fail("invalid_origin", "provide an origin without credentials, path, query or fragment", 2)
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && (u.Scheme != "http" || !local) {
		return "", fail("insecure_origin", "HTTPS is required except for a loopback development server", 2)
	}
	u.Path = ""
	return u.String(), nil
}
func newClient(base, token string) *client {
	return &client{base: base, token: token, http: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (c *client) get(ctx context.Context, path string) ([]byte, error) {
	return c.request(ctx, http.MethodGet, path, nil)
}
func (c *client) request(ctx context.Context, method, path string, body []byte) ([]byte, error) {
	return c.requestContent(ctx, method, path, body, "application/json")
}

func (c *client) requestContent(ctx context.Context, method, path string, body []byte, contentType string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		return nil, fail("invalid_request", "cannot construct request", 2)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	if len(body) > 0 {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("User-Agent", "mark8ly-cli/bootstrap")
	res, err := c.http.Do(req)
	if err != nil {
		if method != "GET" {
			return nil, fail("outcome_unknown", "request interrupted; the operation may have completed; read current state before retrying", 6)
		}
		return nil, fail("network_error", "request failed; check connectivity and the pinned API origin", 6)
	}
	defer func() {
		// The response is consumed, or a more useful request error is returned.
		_ = res.Body.Close()
	}()
	if method != "GET" && res.StatusCode >= 500 {
		return nil, fail("outcome_unknown", "server failed after submission; read current state before retrying", 6)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		e := &failure{Code: "api_error", Message: "API rejected the request", Status: res.StatusCode, exit: 1}
		switch res.StatusCode {
		case 400, 422:
			e.Code = "invalid_parameters"
			e.Message = "server rejected the parameters; run mark8ly schema RESOURCE and check the input fields and validation rules"
			e.exit = 2
			var detail struct {
				Field string `json:"field"`
			}
			data, readErr := io.ReadAll(io.LimitReader(res.Body, 64*1024))
			if readErr == nil && json.Unmarshal(data, &detail) == nil && knownInputField(detail.Field) {
				e.Field = detail.Field
			}

		case 401:
			e.Code = "unauthorized"
			e.Message = "session token is invalid or expired; run mark8ly login YOUR_ADMIN_URL again"
			e.exit = 3
		case 402:
			e.Code = "subscription_inactive"
			e.Message = "store subscription does not permit this operation"
			e.exit = 8
		case 403:
			e.Code = "forbidden"
			e.Message = "operation is not permitted"
			e.exit = 4
		case 404:
			e.Code = "not_found"
			e.Message = "route or resource is unavailable or access is denied; verify API deployment and tenant membership"
			e.exit = 5
		case 409:
			e.Code = "conflict"
			e.Message = "operation conflicts with current state"
			e.exit = 7
		case 429:
			e.Code = "rate_limited"
			e.Message = "rate limit reached; wait before retrying"
			e.exit = 9
		default:
			if res.StatusCode >= 300 && res.StatusCode < 400 {
				e.Code = "redirect_refused"
				e.Message = "API redirected; configure the intended API origin explicitly"
			}
		}
		return nil, e
	}
	if res.StatusCode == http.StatusNoContent {
		return []byte(`{"saved":true}`), nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8*1024*1024+1))
	if err != nil {
		return nil, fail("network_error", "response could not be read", 6)
	}
	if len(raw) > 8*1024*1024 || !json.Valid(raw) {
		return nil, fail("invalid_response", "expected a JSON response no larger than 8 MiB", 1)
	}
	return raw, nil
}
func (c *client) identity(ctx context.Context) (identity, error) {
	raw, err := c.get(ctx, "/api/cli/context")
	if err != nil {
		return identity{}, err
	}
	var response struct {
		Data identity `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil || response.Data.UserID == "" || response.Data.TenantID == "" || response.Data.AuthMethod != "cli_session" {
		return identity{}, fail("invalid_response", "API did not return a verified CLI identity", 1)
	}
	return response.Data, nil
}
func (c *client) stores(ctx context.Context) ([]store, error) {
	raw, err := c.get(ctx, "/api/cli/stores")
	if err != nil {
		return nil, err
	}
	var response struct {
		Data *[]store `json:"data"`
	}
	if err := json.Unmarshal(raw, &response); err != nil || response.Data == nil {
		return nil, fail("invalid_response", "API did not return an authorized stores list", 1)
	}
	return *response.Data, nil
}
func (c *client) adminURL(ctx context.Context, raw string, s store) (string, error) {
	if raw == "" {
		switch c.base {
		case "https://admin.mark8ly.com":
			return "https://" + s.Slug + "-admin.mark8ly.com", nil
		case "https://admin.dev.mark8ly.com":
			return "https://" + s.Slug + "-admin.dev.mark8ly.com", nil
		case "https://admin.mark8ly.dev":
			return "https://" + s.Slug + "-admin.mark8ly.dev", nil
		}
		return "", nil
	}
	normalized, err := origin(raw)
	if err != nil {
		return "", err
	}
	u, _ := url.Parse(normalized)
	for _, domain := range []string{"dev.mark8ly.com", "mark8ly.com", "mark8ly.dev"} {
		if u.Host == s.Slug+"-admin."+domain || u.Host == s.Slug+"-admin-uat."+domain {
			return normalized, nil
		}
	}
	if !strings.HasPrefix(u.Hostname(), "admin.") {
		return "", fail("admin_mismatch", "admin URL must identify the selected store", 4)
	}
	domain := strings.TrimPrefix(u.Hostname(), "admin.")
	data, err := c.get(ctx, "/api/cli/resolve-domain?domain="+url.QueryEscape(domain))
	if err != nil {
		return "", err
	}
	var resolved struct {
		Slug    string `json:"slug"`
		StoreID string `json:"store_id"`
	}
	if err := json.Unmarshal(data, &resolved); err != nil || resolved.Slug != s.Slug || resolved.StoreID != s.ID {
		return "", fail("admin_mismatch", "custom admin domain does not resolve to the selected store", 4)
	}
	return normalized, nil
}
