package slack

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// redirectTo points the poster's client at a test server while the poster
// itself still validates a real hooks.slack.com URL.
func redirectTo(server *httptest.Server) *http.Client {
	target, _ := url.Parse(server.URL)
	c := server.Client()
	base := c.Transport
	c.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme, r.URL.Host = target.Scheme, target.Host
		return base.RoundTrip(r)
	})
	return c
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const hook = "https://hooks.slack.com/services/T000/B000/secret"

func TestNewPosterRejectsAnythingButASlackWebhook(t *testing.T) {
	for _, bad := range []string{
		"", "http://hooks.slack.com/services/T/B/x", "https://evil.example/services/T/B/x",
		"https://hooks.slack.com/api/chat.postMessage", "https://user@hooks.slack.com/services/T/B/x",
		"https://hooks.slack.com/services/T/B/x?redirect=1",
	} {
		if _, err := NewPoster(bad, nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := NewPoster(hook, nil); err != nil {
		t.Fatalf("rejected a valid webhook: %v", err)
	}
}

func TestPosterSendsTextWithoutUnfurlsAndAcceptsOk(t *testing.T) {
	var got map[string]any
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/services/T000/B000/secret" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	post, err := NewPoster(hook, redirectTo(server))
	if err != nil {
		t.Fatal(err)
	}
	if err := post(t.Context(), "ignored", "hello"); err != nil {
		t.Fatal(err)
	}
	if got["text"] != "hello" || got["unfurl_links"] != false || got["unfurl_media"] != false {
		t.Fatalf("payload = %v", got)
	}
}

func TestPosterFailsClosedWithoutLeakingTheURL(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/services/T000/B000/secret" {
			http.Redirect(w, r, "https://elsewhere.example/", http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	post, _ := NewPoster(hook, redirectTo(server))
	err := post(t.Context(), "", "hello")
	if err == nil {
		t.Fatal("accepted a redirect as delivery")
	}
	if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "hooks.slack.com") {
		t.Fatalf("error leaks the webhook: %v", err)
	}
}

func TestPosterRejectsNonOkReplies(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("invalid_token"))
	}))
	defer server.Close()
	post, _ := NewPoster(hook, redirectTo(server))
	if err := post(t.Context(), "", "hello"); err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("err = %v", err)
	}
}

func TestTextNeutralisesMentionsLinksAndFormatting(t *testing.T) {
	got := Text("<!channel> *Big* _deal_ <https://evil|click> & `x`\n")
	for _, bad := range []string{"<!channel>", "<https://evil", "*Big*", "_deal_", "`x`"} {
		if strings.Contains(got, bad) {
			t.Errorf("%q survived in %q", bad, got)
		}
	}
	if !strings.Contains(got, "&amp;") || !strings.Contains(got, "&lt;!channel&gt;") {
		t.Errorf("control characters not escaped: %q", got)
	}
	if n := len([]rune(Text(strings.Repeat("a", 500)))); n != 200 {
		t.Errorf("not truncated: %d runes", n)
	}
}

func TestLinkOnlyAllowsMark8lyHTTPS(t *testing.T) {
	if got := Link("Admin", "https://shop-admin.mark8ly.com/"); got != "<https://shop-admin.mark8ly.com/|Admin>" {
		t.Errorf("got %q", got)
	}
	for _, bad := range []string{"http://shop.mark8ly.com", "https://mark8ly.com.evil.example", "https://x.mark8ly.com/|<!channel>", "javascript:alert(1)"} {
		if got := Link("Admin", bad); got != "" {
			t.Errorf("Link(%q) = %q", bad, got)
		}
	}
}
