package bookmark

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type Handler struct {
	svc *Service
	log *slog.Logger
}

func NewHandler(svc *Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, log: log}
}

func (h *Handler) Toggle(c *gin.Context) {
	var req BookmarkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Thông tin lưu sách không hợp lệ", err))
		return
	}

	res, err := h.svc.Toggle(c.Request.Context(), req.BookID, req.ShelfSlug)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	msg := "Đã bỏ sách khỏi kệ"
	if res.Saved {
		msg = "Đã lưu sách vào kệ"
	}
	httpkit.OK(c, BookmarkDTO{
		Saved:      res.Saved,
		BooksCount: res.BooksCount,
	}, msg)
}
