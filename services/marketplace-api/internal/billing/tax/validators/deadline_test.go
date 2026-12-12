package validators_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mark8ly/marketplace-api/internal/billing/tax"
	"github.com/mark8ly/marketplace-api/internal/billing/tax/validators"
)

type registryTransport func(*http.Request) (*http.Response, error)

func (f registryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestRegistryRequestsHaveBoundedDeadlinesWithoutMutatingSharedClient(t *testing.T) {
	for _, timeout := range []time.Duration{0, time.Second, time.Hour} {
		t.Run(timeout.String(), func(t *testing.T) {
			called := false
			shared := &http.Client{Timeout: timeout, Transport: registryTransport(func(req *http.Request) (*http.Response, error) {
				called = true
				deadline, ok := req.Context().Deadline()
				if !ok || time.Until(deadline) > 10*time.Second {
					t.Error("registry request can wait without a bounded deadline")
				}
				return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
			})}
			v := validators.NewUK(shared, "https://registry.example.test")
			_, err := v.Validate(context.Background(), tax.ValidationRequest{Country: "GB", TaxID: "GB123456789"})
			if err == nil || !called {
				t.Fatal("registry outage was not exercised")
			}
			if shared.Timeout != timeout {
				t.Error("validator mutated a shared HTTP client")
			}
		})
	}
}
