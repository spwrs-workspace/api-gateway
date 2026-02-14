package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

func Logging() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		reqID, _ := c.Get(RequestIDKey)

		log.Printf(
			"[request_id=%v] %s %s → %d (%v)",
			reqID,
			c.Request.Method,
			c.Request.URL.Path,
			status,
			latency,
		)
	}
}