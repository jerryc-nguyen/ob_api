package httpkit

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/platform/apperr"
)

type Response[T any] struct {
	Status  bool   `json:"status"`
	Code    int    `json:"code"`
	Data    T      `json:"data"`
	Message string `json:"message"`
}

func OK[T any](c *gin.Context, data T, message string) {
	c.JSON(http.StatusOK, Response[T]{
		Status:  true,
		Code:    http.StatusOK,
		Data:    data,
		Message: message,
	})
}

func Created[T any](c *gin.Context, data T, message string) {
	c.JSON(http.StatusCreated, Response[T]{
		Status:  true,
		Code:    http.StatusCreated,
		Data:    data,
		Message: message,
	})
}

func Error(c *gin.Context, log *slog.Logger, err error) {
	statusCode := http.StatusInternalServerError
	message := "Đã có lỗi hệ thống, vui lòng thử lại sau"

	if appErr, ok := apperr.As(err); ok {
		switch appErr.Kind {
		case apperr.KindBadRequest:
			statusCode = http.StatusBadRequest
			message = appErr.Message
		case apperr.KindUnauthorized:
			statusCode = http.StatusUnauthorized
			message = appErr.Message
		case apperr.KindForbidden:
			statusCode = http.StatusForbidden
			message = appErr.Message
		case apperr.KindNotFound:
			statusCode = http.StatusNotFound
			message = appErr.Message
		case apperr.KindConflict:
			statusCode = http.StatusConflict
			message = appErr.Message
		case apperr.KindValidation:
			statusCode = http.StatusUnprocessableEntity
			message = appErr.Message
		case apperr.KindServiceUnavailable:
			statusCode = http.StatusServiceUnavailable
			message = appErr.Message
		case apperr.KindInternal:
			if log != nil {
				log.ErrorContext(c.Request.Context(), "internal error", slog.Any("error", err))
			}
		}
	} else if log != nil {
		log.ErrorContext(c.Request.Context(), "unhandled error", slog.Any("error", err))
	}

	c.JSON(statusCode, Response[any]{
		Status:  false,
		Code:    statusCode,
		Data:    nil,
		Message: message,
	})
}
