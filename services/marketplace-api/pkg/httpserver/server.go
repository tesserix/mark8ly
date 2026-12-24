// Package httpserver provides Gin setup with the conventions used across
// mark8ly services. marketplace-api runs two engines — admin and
// storefront — on the same port in MODE=both (local dev) or on one port
// per Knative Service in prod.
package httpserver

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/mark8ly/marketplace-api/internal/httpguard"
	"github.com/mark8ly/marketplace-api/pkg/bgwork"

	"github.com/mark8ly/marketplace-api/internal/middleware"
	"github.com/mark8ly/marketplace-api/internal/mode"
	"github.com/mark8ly/marketplace-api/internal/observability"
)

// bgworkWait caps how long a Lambda response waits for work the request
// started (bgwork); the Lambda timeout is 30 seconds.
const bgworkWait = 15 * time.Second

// Engines holds the Gin engines constructed for the current mode.
// Admin is nil when mode does not run admin; same for Storefront.
type Engines struct {
	Admin      *gin.Engine
	Storefront *gin.Engine
}

// New constructs the Gin engines appropriate for the given mode. Shared
// /health and /ready handlers are mounted on every active engine. Request
// logging and panic recovery are applied uniformly.
func New(env string, m mode.Mode, log *slog.Logger) Engines {
	if env != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}

	build := func(label string) *gin.Engine {
		r := gin.New()
		if err := httpguard.ConfigureProxies(r); err != nil {
			log.Error("invalid proxy trust configuration; forwarded identity disabled")
		}
		r.Use(httpguard.Recovery(log))
		r.Use(bgwork.Middleware(bgworkWait))
		r.Use(observability.SentryGin())
		r.Use(middleware.SecurityHeaders())
		r.Use(middleware.Prometheus())
		r.Use(requestLogger(log.With(slog.String("engine", label))))
		r.Use(httpguard.BodyLimit(httpguard.MaxRequestBodyBytes))
		return r
	}

	var e Engines
	if m.RunsAdmin() {
		e.Admin = build("admin")
	}
	if m.RunsStorefront() {
		e.Storefront = build("storefront")
	}
	return e
}

// MergedForBoth returns a single engine hosting both admin and storefront
// route groups. Used only in MODE=both for local dev convenience where we
// listen on a single port. In production each mode runs its own process
// on its own Knative Service, so MergedForBoth is not called.
func MergedForBoth(env string, log *slog.Logger) *gin.Engine {
	if env != "dev" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	if err := httpguard.ConfigureProxies(r); err != nil {
		log.Error("invalid proxy trust configuration; forwarded identity disabled")
	}
	r.Use(httpguard.Recovery(log))
	r.Use(bgwork.Middleware(bgworkWait))
	r.Use(observability.SentryGin())
	r.Use(middleware.SecurityHeaders())
	r.Use(middleware.Prometheus())
	r.Use(requestLogger(log))
	r.Use(httpguard.BodyLimit(httpguard.MaxRequestBodyBytes))
	return r
}

func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Info("http", slog.String("method", httpguard.Method(c)),
			slog.String("path", httpguard.Route(c)),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("dur", time.Since(start)),
		)
	}
}

// OK returns a 200 JSON response with a canonical body. Use for /health.
func OK(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
