package observability

import (
	"net/http"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/gin-gonic/gin"

	"github.com/mark8ly/marketplace-api/internal/httpguard"
)

// InitSentry starts error reporting and reports whether it did. Without a DSN nothing is
// initialised, and SentryGin passes every request straight through.
func InitSentry(dsn string) (bool, error) {
	if dsn == "" {
		return false, nil
	}
	return true, sentry.Init(SentryOptions(dsn))
}

// SentryOptions is the client configuration. The environment comes from SENTRY_ENVIRONMENT
// (the stage, set by infra/aws).
func SentryOptions(dsn string) sentry.ClientOptions {
	transport := sentry.NewHTTPSyncTransport()
	// Sync: a Lambda can freeze before a background send finishes. Errors are rare; the wait is short.
	transport.Timeout = 2 * time.Second
	return sentry.ClientOptions{
		Dsn: dsn,
		// Empty falls back to the binary's VCS revision.
		Release:        os.Getenv("MARK8LY_RELEASE_SHA"),
		SendDefaultPII: false,
		BeforeSend:     scrubEvent,
		Transport:      transport,
	}
}

var emailPattern = regexp.MustCompile(`[^\s@"'<>(),;:]+@[^\s@"'<>(),;:]+\.[A-Za-z]{2,}`)

// scrubEvent is the last step before an event leaves the process. The request (URL, query,
// headers, cookies, body) and user are dropped whole; emails in messages are masked.
func scrubEvent(e *sentry.Event, _ *sentry.EventHint) *sentry.Event {
	e.Request = nil
	e.User = sentry.User{}
	e.Breadcrumbs = nil
	e.Message = emailPattern.ReplaceAllString(e.Message, "[email]")
	for i := range e.Exception {
		e.Exception[i].Value = emailPattern.ReplaceAllString(e.Exception[i].Value, "[email]")
	}
	return e
}

// SentryGin reports panics and 5xx answers, tagged with the route template, method and status
// only. Install it after httpguard.Recovery: it re-panics so Recovery still answers.
func SentryGin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !sentry.CurrentHub().Client().IsEnabled() {
			c.Next()
			return
		}
		hub := sentry.CurrentHub().Clone()
		route, method := httpguard.Route(c), httpguard.Method(c)
		hub.Scope().SetTags(map[string]string{"route": route, "method": method})
		defer func() {
			if v := recover(); v != nil {
				if v != http.ErrAbortHandler {
					hub.Recover(v)
				}
				panic(v)
			}
		}()
		c.Next()
		if status := c.Writer.Status(); status >= http.StatusInternalServerError {
			hub.Scope().SetTag("status", strconv.Itoa(status))
			hub.CaptureMessage(strconv.Itoa(status) + " " + method + " " + route)
		}
	}
}
