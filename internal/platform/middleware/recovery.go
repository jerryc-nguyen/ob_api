package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/platform/httpkit"
)

func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				if log != nil {
					log.ErrorContext(
						c.Request.Context(),
						"panic recovered",
						slog.Any("panic", rec),
						slog.String("stack", string(debug.Stack())),
					)
				}
				c.AbortWithStatusJSON(http.StatusInternalServerError, httpkit.Response[any]{
					Status:  false,
					Code:    http.StatusInternalServerError,
					Data:    nil,
					Message: "Đã có lỗi hệ thống, vui lòng thử lại sau",
				})
			}
		}()
		c.Next()
	}
}
