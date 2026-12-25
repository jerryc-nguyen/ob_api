package handler

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/modules/book_parsers/tiki"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/sanitizer"
)

type BookParserService interface {
	ParseBookURL(ctx context.Context, rawURL string) (tiki.ParsedBook, error)
}

type Handler struct {
	svc BookParserService
	san *sanitizer.Sanitizer
	log *slog.Logger
}

func New(svc BookParserService, san *sanitizer.Sanitizer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, san: san, log: log}
}

func (h *Handler) Parse(c *gin.Context) {
	var req ParseBookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Link sách không hợp lệ", err))
		return
	}

	book, err := h.svc.ParseBookURL(c.Request.Context(), req.URL)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toParsedBookDTO(book, h.san), "Đã lấy thông tin sách")
}
