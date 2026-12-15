package platformadmin

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

var usageNow = time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)

func TestUsageWindow(t *testing.T) {
	start, end, err := usageWindow("2026-02", usageNow)
	require.NoError(t, err)
	require.Equal(t, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), start)
	require.Equal(t, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), end, "a past month is the whole calendar month")

	// The current month, named or defaulted, is month-to-date.
	for _, m := range []string{"2026-12", ""} {
		start, end, err = usageWindow(m, usageNow)
		require.NoError(t, err)
		require.Equal(t, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), start)
		require.Equal(t, usageNow, end)
	}

	for _, bad := range []string{"2026-13", "2026-1", "26-01", "2026-01-01", "garbage", "2027-01"} {
		_, _, err = usageWindow(bad, usageNow)
		require.ErrorIs(t, err, errInvalidMonth, bad)
	}
}

// An invalid month answers 400 before any query runs (the handler has no DB).
func TestUsageInvalidMonthIs400(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	NewUsageHandler(nil, nil).Register(r.Group(""))

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/usage?month=2026-13", nil))
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "invalid_month")
}
