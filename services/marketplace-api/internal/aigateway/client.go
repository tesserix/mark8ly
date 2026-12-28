// Package aigateway calls the Tesserix agent gateway (agentgateway.tesserix.app)
// with a machine identity from the platform Cognito pool. The gateway stores no
// prompts or completions; it records usage per client for the console.
package aigateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Production endpoints; tests and local fakes pass their own.
const (
	DefaultBaseURL  = "https://agentgateway.tesserix.app"
	DefaultTokenURL = "https://tesserix-platform-agents.auth.ap-south-1.amazoncognito.com/oauth2/token"
	DefaultModel    = "vertex-chat"
	scope           = "agentgateway/invoke"
)

var (
	// ErrUnavailable: the gateway or token endpoint failed; the caller may try again later.
	ErrUnavailable = errors.New("aigateway: unavailable")
	// ErrDenied: the gateway refused the call (policy, quota or rate limit); retrying will not help now.
	ErrDenied = errors.New("aigateway: denied")
	// ErrBadOutput: the model's answer was cut off or did not match the schema's JSON shape.
	ErrBadOutput = errors.New("aigateway: unusable model output")
	// ErrCutOff: the answer hit the output token cap; a smaller request may fit. It is also ErrBadOutput.
	ErrCutOff = fmt.Errorf("%w: answer was cut off", ErrBadOutput)
)

type Config struct {
	BaseURL, TokenURL, ClientID, ClientSecret, Model string
	HTTP                                             *http.Client
	// CallTimeout bounds one chat call; default 90s.
	CallTimeout time.Duration
}

// Check refuses incomplete config and plain http other than to a loopback fake.
func (c Config) Check() error {
	if c.ClientID == "" || len(c.ClientSecret) < 16 {
		return errors.New("aigateway: client id and secret are required")
	}
	for _, raw := range []string{c.BaseURL, c.TokenURL} {
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return fmt.Errorf("aigateway: invalid url %q", raw)
		}
		if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
			return fmt.Errorf("aigateway: %s must use https", u.Host)
		}
	}
	return nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

// Usage is the token count the gateway reported for one call.
type Usage struct{ InputTokens, OutputTokens int }

type Client struct {
	cfg     Config
	mu      sync.Mutex
	token   string
	expires time.Time
	now     func() time.Time
}

func New(cfg Config) *Client {
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = DefaultTokenURL
	}
	if cfg.Model == "" {
		cfg.Model = DefaultModel
	}
	if cfg.CallTimeout == 0 {
		cfg.CallTimeout = 90 * time.Second
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	cfg.BaseURL = strings.TrimSuffix(cfg.BaseURL, "/")
	return &Client{cfg: cfg, now: time.Now}
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.now().Before(c.expires) {
		return c.token, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {scope}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: token: %v", ErrUnavailable, err)
	}
	defer func() { _ = res.Body.Close() }()
	var g struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&g) != nil ||
		!strings.EqualFold(g.TokenType, "bearer") || g.AccessToken == "" || g.ExpiresIn <= 60 {
		return "", fmt.Errorf("%w: token endpoint answered %d", ErrUnavailable, res.StatusCode)
	}
	c.token, c.expires = g.AccessToken, c.now().Add(time.Duration(min(g.ExpiresIn, 1800)-60)*time.Second)
	return c.token, nil
}

func (c *Client) dropToken() {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
}

// JSON asks the model for an answer matching schema and decodes it into out.
// It retries once on a gateway 502/503/504, a network error or an expired token;
// never on a policy, quota or rate-limit refusal.
// MaxOutputTokens is the gateway's cap for vertex-chat; it refuses a request without max_tokens.
const MaxOutputTokens = 4096

func (c *Client) JSON(ctx context.Context, system, user, schemaName string, schema map[string]any, out any) (Usage, error) {
	body, err := json.Marshal(map[string]any{
		"model":      c.cfg.Model,
		"max_tokens": MaxOutputTokens,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
		"response_format": map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": schemaName, "strict": true, "schema": schema}},
	})
	if err != nil {
		return Usage{}, err
	}
	var last error
	for attempt := 0; attempt < 2; attempt++ {
		u, retry, err := c.call(ctx, body, out)
		if err == nil || !retry {
			return u, err
		}
		last = err
	}
	return Usage{}, last
}

func (c *Client) call(ctx context.Context, body []byte, out any) (Usage, bool, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return Usage{}, true, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.CallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Usage{}, false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		return Usage{}, ctx.Err() == nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		c.dropToken()
		return Usage{}, true, fmt.Errorf("%w: token rejected", ErrUnavailable)
	case res.StatusCode == http.StatusForbidden || res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusPaymentRequired:
		return Usage{}, false, fmt.Errorf("%w: gateway answered %d", ErrDenied, res.StatusCode)
	case res.StatusCode == http.StatusBadGateway || res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusGatewayTimeout:
		return Usage{}, true, fmt.Errorf("%w: gateway answered %d", ErrUnavailable, res.StatusCode)
	case res.StatusCode != http.StatusOK:
		return Usage{}, false, fmt.Errorf("%w: gateway answered %d", ErrUnavailable, res.StatusCode)
	}
	var r struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			Prompt     int `json:"prompt_tokens"`
			Completion int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&r); err != nil || len(r.Choices) == 0 {
		return Usage{}, false, fmt.Errorf("%w: no answer", ErrBadOutput)
	}
	u := Usage{InputTokens: r.Usage.Prompt, OutputTokens: r.Usage.Completion}
	if r.Choices[0].FinishReason == "length" {
		return u, false, ErrCutOff
	}
	if err := json.Unmarshal([]byte(r.Choices[0].Message.Content), out); err != nil {
		return u, false, fmt.Errorf("%w: %v", ErrBadOutput, err)
	}
	return u, false, nil
}
