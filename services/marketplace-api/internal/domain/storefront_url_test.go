package domain

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// Without a DB handle or store id the template rule alone applies.
func TestStorefrontBaseURL_TemplateFallback(t *testing.T) {
	cases := map[string]struct{ tmpl, want string }{
		"slug substituted":     {"https://{slug}.mark8ly.com", "https://shop.mark8ly.com"},
		"trailing slash":       {"https://{slug}.mark8ly.com/", "https://shop.mark8ly.com"},
		"no placeholder (dev)": {"http://localhost:4203", "http://localhost:4203"},
		"empty template stays": {"", ""},
	}
	for name, c := range cases {
		if got := StorefrontBaseURL(context.Background(), nil, uuid.New(), "shop", c.tmpl); got != c.want {
			t.Errorf("%s: got %q want %q", name, got, c.want)
		}
	}
}
