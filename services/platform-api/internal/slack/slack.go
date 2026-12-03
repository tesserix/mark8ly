// Package slack posts operator notices to a Slack channel through an incoming
// webhook. It has the same shape as rocketchat.Poster so the outbox handlers
// can use either.
package slack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

// Poster delivers text to the webhook's channel. Slack webhooks have no
// message IDs, so msgID is unused: a delivery that succeeds but is retried
// by the outbox can post twice, which is acceptable for operator notices.
type Poster func(ctx context.Context, msgID, text string) error

// NewPoster validates the webhook URL and returns a Poster bound to it. The
// URL is a credential (anyone holding it can post), so it must come from
// OpenBao and is never logged or returned in errors.
func NewPoster(webhookURL string, client *http.Client) (Poster, error) {
	u, err := url.Parse(strings.TrimSpace(webhookURL))
	if err != nil || u.Scheme != "https" || u.Host != "hooks.slack.com" || u.User != nil ||
		!strings.HasPrefix(u.Path, "/services/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("slack: an https://hooks.slack.com/services/ webhook URL is required")
	}
	c := http.Client{Timeout: 5 * time.Second}
	if client != nil {
		c = *client
	}
	// A redirect would carry the message, and possibly the URL path, elsewhere.
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	target := u.String()

	return func(ctx context.Context, _ string, text string) error {
		body, err := json.Marshal(map[string]any{"text": text, "unfurl_links": false, "unfurl_media": false})
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
		if err != nil {
			return errors.New("slack: building request failed")
		}
		req.Header.Set("Content-Type", "application/json")
		res, err := c.Do(req)
		if err != nil {
			// The error text can include the URL, so it is not wrapped.
			return errors.New("slack: delivery failed")
		}
		defer res.Body.Close()
		reply, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		if res.StatusCode != http.StatusOK || strings.TrimSpace(string(reply)) != "ok" {
			return fmt.Errorf("slack: delivery rejected with status %d", res.StatusCode)
		}
		return nil
	}, nil
}

// Text makes untrusted merchant input safe inside a Slack mrkdwn message:
// no control characters, no links or mentions (Slack's control characters
// &, < and > are escaped), no formatting, at most 200 runes.
func Text(value string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value))
	if len(runes) > 200 {
		runes = runes[:200]
	}
	s := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(string(runes))
	// Zero-width space after formatting characters stops *bold*, _italic_,
	// ~strike~ and `code` from forming out of merchant input.
	return strings.NewReplacer("*", "*​", "_", "_​", "~", "~​", "`", "`​").Replace(s)
}

// Link renders a mrkdwn link only for https URLs on mark8ly.com or its
// subdomains; anything else is dropped rather than shown.
func Link(label, raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || strings.ContainsAny(raw, "|<> \r\n") ||
		(u.Hostname() != "mark8ly.com" && !strings.HasSuffix(u.Hostname(), ".mark8ly.com")) {
		return ""
	}
	return "<" + u.String() + "|" + label + ">"
}
