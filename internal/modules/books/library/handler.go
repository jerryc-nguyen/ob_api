package library

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/sanitizer"
)

type LibraryService interface {
	ListUserBooks(ctx context.Context, userSlug string, p httpkit.Pagination) (UserBooksResult, error)
	AddMyBook(ctx context.Context, input AddMyBookInput) (presenter.BookItem, bool, error)
	UpdateMyBook(ctx context.Context, id int64, input UpdateMyBookInput) (presenter.BookItem, error)
	DeleteMyBook(ctx context.Context, id int64) error
}

type Handler struct {
	svc       LibraryService
	photoHost string
	san       *sanitizer.Sanitizer
	log       *slog.Logger
}

func NewHandler(svc LibraryService, san *sanitizer.Sanitizer, log *slog.Logger) *Handler {
	return &Handler{svc: svc, san: san, log: log}
}

func (h *Handler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *Handler) UserBooks(c *gin.Context) {
	p := httpkit.ParsePagination(c)
	res, err := h.svc.ListUserBooks(c.Request.Context(), c.Param("slug"), p)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, UserBooksDTO{
		User:  toUserProfileDTO(res.User, h.photoHost),
		Items: presenter.ToBookDTOs(res.Items, h.san, h.photoHost),
		Meta:  res.Meta,
	}, "OK")
}

func (h *Handler) Add(c *gin.Context) {
	var req AddMyBookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu sách không hợp lệ", err))
		return
	}

	item, created, err := h.svc.AddMyBook(c.Request.Context(), AddMyBookInput{
		ProductKey:            req.ProductKey,
		SourceKey:             req.SourceKey,
		Name:                  req.Name,
		Author:                req.Author,
		Description:           req.Description,
		Isbn13:                req.Isbn13,
		CoverImageURL:         req.CoverImageURL,
		ImageURLs:             req.ImageURLs,
		Publisher:             req.Publisher,
		Company:               req.Company,
		Translator:            req.Translator,
		PageCount:             req.PageCount,
		Size:                  req.Size,
		CoverType:             req.CoverType,
		PublishedAt:           req.PublishedAt,
		UserUploadedImageURLs: req.UserUploadedImageURLs,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	dto := presenter.ToBookDTO(item, h.san, h.photoHost)
	if !created {
		httpkit.OK(c, dto, "Sách đã có trong thư viện")
		return
	}
	if req.ProductKey != "" {
		httpkit.Created(c, dto, "Đã thêm sách vào thư viện")
		return
	}
	httpkit.Created(c, dto, "Đã tạo sách mới trong thư viện")
}

func (h *Handler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID sách không hợp lệ", err))
		return
	}

	var req UpdateMyBookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu cập nhật không hợp lệ", err))
		return
	}

	item, err := h.svc.UpdateMyBook(c.Request.Context(), id, UpdateMyBookInput{
		Name:        req.Name,
		Author:      req.Author,
		Description: req.Description,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, presenter.ToBookDTO(item, h.san, h.photoHost), "Đã cập nhật sách")
}

func (h *Handler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID sách không hợp lệ", err))
		return
	}

	if err := h.svc.DeleteMyBook(c.Request.Context(), id); err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK[any](c, nil, "Đã xóa sách khỏi thư viện")
}
