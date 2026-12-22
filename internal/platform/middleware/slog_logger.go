package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

func SlogLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/up" {
			c.Next()
			return
		}

		start := time.Now()
		c.Next()

		if log != nil {
			log.InfoContext(
				c.Request.Context(),
				"http request",
				slog.String("method", c.Request.Method),
				slog.String("path", c.Request.URL.Path),
				slog.Int("status", c.Writer.Status()),
				slog.Int64("latency_ms", time.Since(start).Milliseconds()),
				slog.String("client_ip", c.ClientIP()),
			)
		}
	}
}
