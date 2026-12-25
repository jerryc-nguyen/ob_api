package devlog

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func (l *Logger) GinMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if _, skip := l.skipPaths[path]; skip {
			c.Next()
			return
		}

		start := time.Now()
		fullPath := path
		if rawQuery := c.Request.URL.RawQuery; rawQuery != "" {
			fullPath += "?" + rawQuery
		}

		l.printf("\nStarted %s %q for %s at %s\n",
			c.Request.Method,
			fullPath,
			c.ClientIP(),
			start.Format("2006-01-02 15:04:05 -0700"),
		)

		if callerID := strings.TrimSpace(c.GetHeader("X-Caller-Id")); callerID != "" {
			l.printf("  Caller-ID: %s\n", callerID)
		}

		if params := l.extractParams(c); len(params) > 0 {
			if encoded, err := json.Marshal(params); err == nil {
				l.printf("  Parameters: %s\n", string(encoded))
			}
		}

		c.Next()

		status := c.Writer.Status()
		latencyMs := float64(time.Since(start).Microseconds()) / 1000.0
		statusColor := ansiGreen
		if status >= 500 {
			statusColor = ansiRed
		} else if status >= 400 {
			statusColor = ansiYellow
		}

		l.printf("%s\n", l.colorize(statusColor,
			formatCompleted(status, http.StatusText(status), latencyMs),
		))
	}
}

func formatCompleted(status int, text string, latencyMs float64) string {
	return strings.TrimSpace(
		"Completed " + itoa(status) + " " + text + " in " + formatMs(latencyMs),
	)
}

func (l *Logger) extractParams(c *gin.Context) map[string]any {
	params := make(map[string]any)
	for k, vals := range c.Request.URL.Query() {
		if l.isRedacted(k) {
			params[k] = "[FILTERED]"
		} else if len(vals) == 1 {
			params[k] = vals[0]
		} else {
			params[k] = vals
		}
	}

	if c.Request.Body != nil && strings.Contains(c.GetHeader("Content-Type"), "application/json") {
		raw, err := io.ReadAll(io.LimitReader(c.Request.Body, l.maxBodySize))
		if err == nil {
			_ = c.Request.Body.Close()
			c.Request.Body = io.NopCloser(bytes.NewBuffer(raw))

			if len(bytes.TrimSpace(raw)) > 0 {
				var bodyMap map[string]any
				if json.Unmarshal(raw, &bodyMap) == nil {
					l.redactMap(bodyMap)
					for k, v := range bodyMap {
						params[k] = v
					}
				}
			}
		}
	}
	return params
}

func (l *Logger) redactMap(m map[string]any) {
	for k, v := range m {
		if l.isRedacted(k) {
			m[k] = "[FILTERED]"
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			l.redactMap(nested)
		}
	}
}

func (l *Logger) isRedacted(key string) bool {
	_, ok := l.redactKeys[strings.ToLower(key)]
	return ok
}
