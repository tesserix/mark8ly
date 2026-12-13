package shippingconnect

import (
	"context"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type connectorFunc func(context.Context, Input) Output

func (f connectorFunc) Connect(ctx context.Context, in Input) Output { return f(ctx, in) }
func TestCredentialHTTPNeverEchoesMalformedBodyOrPanic(t *testing.T) {
	h := Handler(connectorFunc(func(context.Context, Input) Output { panic("synthetic-sensitive-key") }))
	for _, body := range []string{`{"api_key":"synthetic-sensitive-key","unknown":true}`, `{"api_key":"synthetic-sensitive-key"}`} {
		out := httptest.NewRecorder()
		h.ServeHTTP(out, httptest.NewRequest(http.MethodPost, "/connect", strings.NewReader(body)))
		require.GreaterOrEqual(t, out.Code, 400)
		require.NotContains(t, out.Body.String(), "synthetic-sensitive-key")
		require.Equal(t, "no-store", out.Header().Get("Cache-Control"))
	}
}
func TestProvisionerRemoteRequiresFixedTLSLambdaEndpoint(t *testing.T) {
	for _, url := range []string{"http://example.com", "https://example.com", "https://user@a.lambda-url.ap-south-1.on.aws", "https://a.lambda-url.ap-south-1.on.aws/?key=secret"} {
		_, err := NewRemote(url, nil)
		require.Error(t, err)
	}
}
