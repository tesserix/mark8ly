package email

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

type countSender struct{ to []string }

func (c *countSender) Send(_ context.Context, m Message) error { c.to = append(c.to, m.To); return nil }

func TestWithAllowlist(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	next := &countSender{}
	s := WithAllowlist(next, ParseAllowlist(" A@x.com, ,b@x.com"), log)
	for _, to := range []string{"a@X.com", "c@x.com", "b@x.com"} {
		if err := s.Send(context.Background(), Message{To: to}); err != nil {
			t.Fatal(err)
		}
	}
	if len(next.to) != 2 || next.to[0] != "a@X.com" || next.to[1] != "b@x.com" {
		t.Fatalf("sent to %v, want a and b only", next.to)
	}
	if WithAllowlist(next, ParseAllowlist(""), log) != Sender(next) {
		t.Fatal("empty allowlist must not wrap")
	}
}
