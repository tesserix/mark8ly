package httpguard

import (
	"github.com/gin-gonic/gin"
	"net/http"
)

// MaxRequestBodyBytes bounds uploads and parser memory across every API engine.
const MaxRequestBodyBytes int64 = 32 << 20

// BodyLimit bounds reads even when Content-Length is absent or dishonest.
// Chunked requests surface MaxBytesError to the endpoint's existing input-error mapper.
func BodyLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > limit {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "request_too_large", "message": "request body exceeds the upload limit"})
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		}
		c.Next()
	}
}
