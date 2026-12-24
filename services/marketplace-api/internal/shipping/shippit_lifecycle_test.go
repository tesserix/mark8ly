package shipping

import (
	"encoding/json"
	"github.com/stretchr/testify/require"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestShippitCannotPurchaseWithoutDurableJournal(t *testing.T) {
	c, err := NewShippitCarrier("synthetic-key", "test", nil)
	require.NoError(t, err)
	c.baseURL = "http://must-not-call.invalid"
	_, err = c.CreateShipment(t.Context(), ShipmentRequest{OrderID: "order"})
	require.ErrorContains(t, err, "durable")
}
func TestShippitTrackingChecksAccountAndUsesNewestEvent(t *testing.T) {
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if r.URL.Path == "/orders/PPsynthetic" {
			_, _ = w.Write([]byte(`{"response":{"tracking_number":"PPsynthetic","status":"completed"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"response":{"tracking_number":"PPsynthetic","success":true,"track":[{"status":"Completed","date":"2026-12-12T00:00:00.000Z","timestamp":50000},{"status":"In Transit","date":"2026-12-11","timestamp":"12:00:00"}]}}`))
	}))
	t.Cleanup(server.Close)
	c, _ := NewShippitCarrier("synthetic-key", "test", nil)
	c.baseURL = server.URL
	out, err := c.GetTracking(t.Context(), "PPsynthetic")
	require.NoError(t, err)
	require.Equal(t, []string{"/orders/PPsynthetic", "/orders/PPsynthetic/tracking"}, paths)
	require.Equal(t, "delivered", out.Status)
	require.Len(t, out.Events, 2)
	require.Equal(t, "delivered", out.Events[1].Status)
}
func TestShippitCancellationVerifiesAccountAndRejectsUnsafeIdentifiers(t *testing.T) {
	paths := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		require.NoError(t, json.NewEncoder(w).Encode(map[string]any{"response": map[string]string{"tracking_number": "PPsynthetic", "status": "cancelled"}}))
	}))
	t.Cleanup(server.Close)
	c, _ := NewShippitCarrier("synthetic-key", "test", nil)
	c.baseURL = server.URL
	require.Error(t, c.CancelShipment(t.Context(), "../merchant"))
	require.Empty(t, paths)
	require.NoError(t, c.CancelShipment(t.Context(), "PPsynthetic"))
	require.Equal(t, []string{"GET /orders/PPsynthetic", "DELETE /orders/PPsynthetic"}, paths)
}

type shippitTransportFunc func(*http.Request) (*http.Response, error)

func (f shippitTransportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestShippitLabelDownloadNeverForwardsBearerKey(t *testing.T) {
	var downloaded bool
	c, _ := NewShippitCarrier("synthetic-private-key", "test", shippitTransportFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"response":{"tracking_number":"PPsynthetic","status":"ready_for_pick_up"}}`
		if r.URL.Host == "shippit-staging.s3.amazonaws.com" {
			downloaded = true
			require.Empty(t, r.Header.Get("Authorization"))
			body = "%PDF-synthetic document"
		} else {
			require.Equal(t, "Bearer synthetic-private-key", r.Header.Get("Authorization"))
			if strings.HasSuffix(r.URL.Path, "/label") {
				body = `{"response":{"qualified_url":"https://shippit-staging.s3.amazonaws.com/uploads/label/test.pdf"}}`
			}
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}))
	data, ct, err := c.FetchLabel(t.Context(), "PPsynthetic")
	require.NoError(t, err)
	require.True(t, downloaded)
	require.Equal(t, "application/pdf", ct)
	require.Equal(t, "%PDF-synthetic document", string(data))
	for _, target := range []string{"http://shippit-staging.s3.amazonaws.com/uploads/a.pdf", "https://127.0.0.1/uploads/a.pdf", "https://shippit-staging.s3.amazonaws.com.evil.example/uploads/a.pdf", "https://user@shippit-staging.s3.amazonaws.com/uploads/a.pdf", "https://shippit-staging.s3.amazonaws.com/private/a.pdf"} {
		require.False(t, shippitDocumentURL(target))
	}
}
func TestShippitLabelRedirectDoesNotReachAnotherHost(t *testing.T) {
	calls := 0
	c, _ := NewShippitCarrier("synthetic-private-key", "test", shippitTransportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		body := `{"response":{"tracking_number":"PPsynthetic","status":"ready_for_pick_up"}}`
		headers := http.Header{}
		status := 200
		if strings.HasSuffix(r.URL.Path, "/label") {
			body = `{"response":{"qualified_url":"https://shippit-staging.s3.amazonaws.com/uploads/label/test.pdf"}}`
		}
		if r.URL.Host == "shippit-staging.s3.amazonaws.com" {
			status = 302
			headers.Set("Location", "https://attacker.example/label.pdf")
		}
		require.NotEqual(t, "attacker.example", r.URL.Host)
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}))
	_, _, err := c.FetchLabel(t.Context(), "PPsynthetic")
	require.Error(t, err)
	require.Equal(t, 3, calls)
	require.NotContains(t, err.Error(), "synthetic-private-key")
}

func TestShippitDamageAndLossAreExceptions(t *testing.T) {
	for _, status := range []string{"lost", "damaged"} {
		require.Equal(t, "exception", shippitStatus(status))
	}
}

func TestShippitRegionalStagingPDF(t *testing.T) {
	const host = "shippit-web-staging.s3.ap-southeast-2.amazonaws.com"
	c, _ := NewShippitCarrier("synthetic", "test", shippitTransportFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"response":{"tracking_number":"PPsynthetic","status":"ready_for_pickup"}}`
		if r.URL.Host == host {
			require.Empty(t, r.Header.Get("Authorization"))
			body = "%PDF-fixture"
		} else if strings.HasSuffix(r.URL.Path, "/label") {
			body = `{"response":{"qualified_url":"https://` + host + `/uploads/label/demo.pdf","order":{"tracking_number":"PPsynthetic"}}}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	}))
	data, _, err := c.FetchLabel(t.Context(), "PPsynthetic")
	require.NoError(t, err)
	require.Equal(t, "%PDF-fixture", string(data))
	require.False(t, shippitDocumentURL("https://"+host+".example.org/uploads/label/demo.pdf"))
}

func TestShippitUnwrappedOrderUsesIdentifiedTracking(t *testing.T) {
	for _, tracking := range []string{"PPsynthetic", "PPother"} {
		c, _ := NewShippitCarrier("synthetic", "test", shippitTransportFunc(func(r *http.Request) (*http.Response, error) {
			body := `{"state":"ready_for_pickup","courier_allocation":"AramexAuNz","retailer_invoice":"synthetic-order","retailer_reference":"synthetic-reference"}`
			if strings.HasSuffix(r.URL.Path, "/tracking") {
				body = `{"response":{"success":true,"tracking_number":"` + tracking + `","track":[{"date":"2026-12-20","timestamp":"12:01:02","status":"in_transit"}]}}`
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
		}))
		got, err := c.GetTracking(t.Context(), "PPsynthetic")
		if tracking == "PPother" {
			require.Error(t, err)
			continue
		}
		require.NoError(t, err)
		require.Equal(t, "in_transit", got.Status)
	}
}

func TestShippitPickupIsDistinctFromUnbooked(t *testing.T) {
	require.Equal(t, "ready_for_pickup", shippitStatus("ready_for_pickup"))
	require.Equal(t, "pending", shippitStatus("order_placed"))
}

func TestShippitRetriesOnlyProcessingLabels(t *testing.T) {
	shippitLabelPoll = time.Millisecond
	t.Cleanup(func() { shippitLabelPoll = time.Second })
	for _, tt := range []struct {
		code  string
		calls int
	}{
		{"label_failed_order_processing", 2}, {"label_failed_still_generating", 2}, {"order_not_available_to_label", 2}, {"label_failed_invalid_quote", 1},
	} {
		t.Run(tt.code, func(t *testing.T) {
			calls := 0
			c, _ := NewShippitCarrier("fixture", "test", shippitTransportFunc(func(r *http.Request) (*http.Response, error) {
				require.Equal(t, http.MethodGet, r.Method)
				require.Equal(t, "/api/3/orders/PPexample/label", r.URL.Path)
				calls++
				status := 200
				body := `{"response":{"qualified_url":"https://shippit-web-staging.s3.ap-southeast-2.amazonaws.com/uploads/label/example.pdf"}}`
				if calls == 1 {
					status = 422
					body = `{"error":"` + tt.code + `","error_description":"private fixture"}`
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			}))
			_, err := c.label(t.Context(), "PPexample", false)
			require.Equal(t, tt.calls, calls)
			if tt.calls == 1 {
				require.Error(t, err)
				require.NotContains(t, err.Error(), "private fixture")
			} else {
				require.NoError(t, err)
			}
		})
	}
}

// A just-created order answers order_not_available_to_label for a few
// seconds; the label is fetched once it is ready, within Shippit's 8 polls.
func TestShippitWaitsForANewOrdersLabel(t *testing.T) {
	shippitLabelPoll = time.Millisecond
	t.Cleanup(func() { shippitLabelPoll = time.Second })
	for _, tt := range []struct {
		notReady int
		ok       bool
	}{{7, true}, {8, false}} {
		calls := 0
		c, _ := NewShippitCarrier("fixture", "test", shippitTransportFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls <= tt.notReady {
				return &http.Response{StatusCode: 422, Body: io.NopCloser(strings.NewReader(`{"error":"order_not_available_to_label"}`))}, nil
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"response":{"qualified_url":"https://shippit-web-staging.s3.ap-southeast-2.amazonaws.com/uploads/label/example.pdf"}}`))}, nil
		}))
		_, err := c.label(t.Context(), "PPexample", false)
		if tt.ok {
			require.NoError(t, err)
		} else {
			require.ErrorIs(t, err, ErrShippitLabelPending, "still not ready after 8 polls: the merchant is told to retry")
			require.Equal(t, 8, calls)
		}
	}
}
