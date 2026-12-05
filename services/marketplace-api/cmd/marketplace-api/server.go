package main

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

// withPlatform sends /platform/* to the platform handler with the prefix removed, so it sees
// the paths it served as platform-api. Everything else goes to app. A nil platform is a no-op.
func withPlatform(app, platform http.Handler) http.Handler {
	if platform == nil {
		return app
	}
	stripped := http.StripPrefix("/platform", platform)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/platform" || strings.HasPrefix(r.URL.Path, "/platform/") {
			stripped.ServeHTTP(w, r)
			return
		}
		app.ServeHTTP(w, r)
	})
}

// newHTTPServer builds the listener with the timeouts a bare &http.Server
// leaves at zero. ReadTimeout and WriteTimeout stay unset on purpose:
// media uploads and CSV exports legitimately run long, and a blanket cap
// would truncate them.
func newHTTPServer(port int, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}
