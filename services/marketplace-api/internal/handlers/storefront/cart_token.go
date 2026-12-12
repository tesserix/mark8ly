package storefront

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// cartTokenCookie names the opaque cart identifier holds are keyed by. It is
// httpOnly so a shopper cannot forge another cart's token and release their
// holds; it carries no identity and no store scope of its own.
const cartTokenCookie = "mp_cart"

// cartHoldTTLMinutes is how long a checkout may sit on reserved stock. Long
// enough to enter card details, short enough that an abandoned checkout does
// not park inventory for the rest of the day.
const cartHoldTTLMinutes = 15

// readCartToken reads the caller's cart token, or "" when they have none.
func readCartToken(c *gin.Context) string {
	v, err := c.Cookie(cartTokenCookie)
	if err != nil {
		return ""
	}
	if _, err := uuid.Parse(v); err != nil {
		return ""
	}
	return v
}

// ensureCartToken returns the caller's cart token, minting and setting one
// when they have none.
func ensureCartToken(c *gin.Context, secure bool) string {
	if t := readCartToken(c); t != "" {
		return t
	}
	t := uuid.NewString()
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(cartTokenCookie, t, cartHoldTTLMinutes*60, "/", "", secure, true)
	return t
}

// clearCartToken expires the cookie once its holds are gone.
func clearCartToken(c *gin.Context, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(cartTokenCookie, "", -1, "/", "", secure, true)
}
