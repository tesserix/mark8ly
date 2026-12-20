package gate

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

// Resolver finds the gate for a request. ok=false means the request names no
// store to judge. Each surface (admin, storefront) supplies its own, because
// only they know where the store lives on the request.
type Resolver func(c *gin.Context) (g Gate, ok bool, err error)

// Refusal is how a surface tells its client the store may not act.
type Refusal struct {
	Status int
	Body   func(c *gin.Context, g Gate) any
}

// Guard is the one enforcement point for "may this store act right now".
// exempt (optional) lets recovery routes through; a lookup error fails open so
// a billing outage cannot take trading down with it.
func Guard(resolve Resolver, refuse Refusal, exempt func(*gin.Context) bool, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if exempt != nil && exempt(c) {
			c.Next()
			return
		}
		g, ok, err := resolve(c)
		if err != nil {
			if logger != nil {
				logger.Error("billing gate lookup failed; allowing request", "err", err)
			}
			c.Next()
			return
		}
		if !ok || g.AcceptsOrders {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(refuse.Status, refuse.Body(c, g))
	}
}
