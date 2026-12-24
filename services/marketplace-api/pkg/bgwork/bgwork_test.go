package bgwork

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestWaitReturnsOnceWorkFinishes(t *testing.T) {
	var done atomic.Bool
	Go(func() { time.Sleep(50 * time.Millisecond); done.Store(true) })
	if !Wait(2 * time.Second) {
		t.Fatal("Wait timed out")
	}
	if !done.Load() {
		t.Fatal("Wait returned before the work finished")
	}
	if !Wait(10 * time.Millisecond) {
		t.Fatal("Wait with nothing running must return at once")
	}
}

func TestWaitGivesUpAfterMax(t *testing.T) {
	release := make(chan struct{})
	Go(func() { <-release })
	if Wait(20 * time.Millisecond) {
		t.Fatal("Wait reported finished while work was still running")
	}
	close(release)
	if !Wait(2 * time.Second) {
		t.Fatal("Wait timed out after release")
	}
}

// On Lambda the response must not complete before the request's work does:
// the instance is frozen as soon as it does.
func TestMiddlewareHoldsTheResponseOnLambda(t *testing.T) {
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "test")
	gin.SetMode(gin.TestMode)
	var sent atomic.Bool
	r := gin.New()
	r.Use(Middleware(2 * time.Second))
	r.POST("/x", func(c *gin.Context) {
		Go(func() { time.Sleep(50 * time.Millisecond); sent.Store(true) })
		c.Status(http.StatusAccepted)
	})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/x", nil))
	if !sent.Load() {
		t.Fatal("response completed before the background work")
	}
}
