package aigateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

type fake struct {
	tokens, calls atomic.Int32
	status        []int // per chat call; 200 once exhausted
}

func (f *fake) server(t *testing.T) *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		f.tokens.Add(1)
		if u, p, ok := r.BasicAuth(); !ok || u != "client" || p != "fixture-secret-0000" {
			t.Errorf("token request without the client's basic auth")
		}
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("scope") != "agentgateway/invoke" {
			t.Errorf("token form = %v", r.Form)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "fixture-machine", "token_type": "Bearer", "expires_in": 1800})
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		n := int(f.calls.Add(1)) - 1
		if n < len(f.status) && f.status[n] != 200 {
			w.WriteHeader(f.status[n])
			return
		}
		if r.Header.Get("Authorization") != "Bearer fixture-machine" {
			t.Errorf("chat without the bearer token")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		rf, _ := body["response_format"].(map[string]any)
		// The gateway refuses vertex-chat without an integer max_tokens of 1-4096.
		if body["model"] != "vertex-chat" || rf["type"] != "json_schema" || body["max_tokens"] != float64(MaxOutputTokens) {
			t.Errorf("body = %v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]any{"content": `{"answer":"42"}`}}},
			"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 3},
		})
	})
	return httptest.NewServer(mux)
}

func client(srv *httptest.Server) *Client {
	return New(Config{BaseURL: srv.URL, TokenURL: srv.URL + "/oauth2/token", ClientID: "client", ClientSecret: "fixture-secret-0000", HTTP: srv.Client()})
}

func ask(c *Client) (string, Usage, error) {
	var out struct{ Answer string }
	u, err := c.JSON(context.Background(), "system", "user", "answer", map[string]any{"type": "object"}, &out)
	return out.Answer, u, err
}

func TestTokenCachedUntilExpiry(t *testing.T) {
	f := &fake{}
	srv := f.server(t)
	defer srv.Close()
	c := client(srv)
	for range 3 {
		got, u, err := ask(c)
		if err != nil || got != "42" || u.InputTokens != 10 || u.OutputTokens != 3 {
			t.Fatalf("got %q %+v %v", got, u, err)
		}
	}
	if f.tokens.Load() != 1 {
		t.Errorf("token fetched %d times, want 1", f.tokens.Load())
	}
}

func TestRetriesOnceOn503(t *testing.T) {
	f := &fake{status: []int{503}}
	srv := f.server(t)
	defer srv.Close()
	if got, _, err := ask(client(srv)); err != nil || got != "42" {
		t.Fatalf("got %q %v", got, err)
	}
	f2 := &fake{status: []int{503, 503}}
	srv2 := f2.server(t)
	defer srv2.Close()
	if _, _, err := ask(client(srv2)); !errors.Is(err, ErrUnavailable) || f2.calls.Load() != 2 {
		t.Fatalf("err %v after %d calls, want ErrUnavailable after 2", err, f2.calls.Load())
	}
}

func TestNoRetryOnPolicyDenied(t *testing.T) {
	for _, code := range []int{403, 429} {
		f := &fake{status: []int{code}}
		srv := f.server(t)
		if _, _, err := ask(client(srv)); !errors.Is(err, ErrDenied) || f.calls.Load() != 1 {
			t.Errorf("%d: err %v after %d calls, want ErrDenied after 1", code, err, f.calls.Load())
		}
		srv.Close()
	}
}

func TestRefusesPlainHTTPExceptLoopback(t *testing.T) {
	if err := (Config{BaseURL: "http://agentgateway.example", TokenURL: "https://t.example/oauth2/token", ClientID: "c", ClientSecret: "fixture-secret-0000"}).Check(); err == nil {
		t.Error("a plain-http gateway must be refused")
	}
	if err := (Config{BaseURL: "http://127.0.0.1:8099", TokenURL: "http://127.0.0.1:8099/oauth2/token", ClientID: "c", ClientSecret: "fixture-secret-0000"}).Check(); err != nil {
		t.Errorf("a local fake must be allowed: %v", err)
	}
}
