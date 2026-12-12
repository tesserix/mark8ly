// Package httpguard owns safe HTTP diagnostics and proxy trust for API engines.
package httpguard

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
)

// ConfigureProxies trusts only explicitly configured peers, never arbitrary internet headers.
func ConfigureProxies(r *gin.Engine) error {
	var proxies []string
	if value := strings.TrimSpace(os.Getenv("TRUSTED_PROXY_CIDRS")); value != "" {
		proxies = strings.Split(value, ",")
		for i := range proxies {
			proxies[i] = strings.TrimSpace(proxies[i])
		}
	}
	if os.Getenv("TRUSTED_VIEWER_IP_HEADER") == "true" {
		// Only explicitly trusted peers may supply the CloudFront viewer proof.
		r.RemoteIPHeaders = []string{"X-Mark8ly-Viewer-IP", "X-Forwarded-For"}
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		r.ForwardedByClientIP = false
		return err
	}
	return nil
}

// Route returns a bounded route template, without identifiers or attacker-controlled 404 paths.
func Route(c *gin.Context) string {
	if path := c.FullPath(); path != "" {
		return path
	}
	return "unmatched"
}

// Recovery never serializes the request, headers, panic value or stack-local data.
func Recovery(log *slog.Logger) gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		log.ErrorContext(c.Request.Context(), "http panic recovered", "method", Method(c), "route", Route(c))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "internal", "message": "an internal error occurred"})
	})
}

// Method bounds diagnostic cardinality without changing HTTP dispatch.
func Method(c *gin.Context) string {
	switch c.Request.Method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return c.Request.Method
	default:
		return "OTHER"
	}
}
