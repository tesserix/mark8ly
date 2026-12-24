// Package bgwork runs work a request starts but does not wait for (emails,
// alerts, analytics) without losing it on Lambda.
//
// The Lambda Web Adapter ends the invocation when the response is sent, and
// Lambda freezes the instance. A goroutine the request started then sleeps
// until the next request thaws the instance, by which time its timeout has
// passed, so the email is never sent (S1 F177: receipt and invoice emails
// lost on dev). Go tracks the work; Middleware holds the response until it
// finishes, on Lambda only.
package bgwork

import (
	"os"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

var (
	mu   sync.Mutex
	n    int
	idle = closed()
)

func closed() chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}

// Go runs f in a goroutine that Wait accounts for.
func Go(f func()) {
	mu.Lock()
	if n == 0 {
		idle = make(chan struct{})
	}
	n++
	mu.Unlock()
	go func() {
		defer func() {
			mu.Lock()
			n--
			if n == 0 {
				close(idle)
			}
			mu.Unlock()
		}()
		f()
	}()
}

// Wait blocks until no work from Go is running, or max passes. It reports
// whether the work finished.
func Wait(max time.Duration) bool {
	mu.Lock()
	ch := idle
	mu.Unlock()
	t := time.NewTimer(max)
	defer t.Stop()
	select {
	case <-ch:
		return true
	case <-t.C:
		return false
	}
}

// Middleware waits, after the handler, for the work the request started.
// A Lambda instance serves one request at a time, so all running work is
// this request's. Off Lambda (local, containers) responses are not held.
func Middleware(max time.Duration) gin.HandlerFunc {
	if os.Getenv("AWS_LAMBDA_FUNCTION_NAME") == "" {
		return func(c *gin.Context) { c.Next() }
	}
	return func(c *gin.Context) {
		c.Next()
		Wait(max)
	}
}
