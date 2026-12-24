package handler

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/modules/collections/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
)

type CollectionService interface {
	ListCollections(ctx context.Context, userSlug, tagType string, p httpkit.Pagination) ([]service.CollectionWithOwner, httpkit.PaginationMeta, error)
	ListMyShelves(ctx context.Context, bookID *int64) ([]service.MyShelfItem, error)
	CreateCollection(ctx context.Context, input service.CreateCollectionInput) (service.CollectionWithOwner, error)
	UpdateCollection(ctx context.Context, input service.UpdateCollectionInput) (service.CollectionWithOwner, error)
	CollectionDetail(ctx context.Context, slug, userSlug string, p httpkit.Pagination) (service.CollectionDetailResult, error)
	ToggleBook(ctx context.Context, input service.ToggleBookInput) (service.ToggleBookResult, error)
}

type CollectionHandler struct {
	svc       CollectionService
	photoHost string
	log       *slog.Logger
}

func NewCollectionHandler(svc CollectionService, log *slog.Logger) *CollectionHandler {
	return &CollectionHandler{svc: svc, log: log}
}

func (h *CollectionHandler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *CollectionHandler) List(c *gin.Context) {
	p := httpkit.ParsePagination(c)
	items, meta, err := h.svc.ListCollections(c.Request.Context(), c.Query("user_slug"), c.Query("type"), p)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, httpkit.PaginatedData[CollectionDTO]{
		Items: toCollectionDTOs(items, h.photoHost),
		Meta:  meta,
	}, "OK")
}

func (h *CollectionHandler) MyShelves(c *gin.Context) {
	var bookIDPtr *int64
	if raw := c.Query("book_id"); raw != "" {
		parsed, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || parsed <= 0 {
			httpkit.Error(c, h.log, apperr.Validation("book_id không hợp lệ", err))
			return
		}
		bookIDPtr = &parsed
	}

	items, err := h.svc.ListMyShelves(c.Request.Context(), bookIDPtr)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toMyShelfDTOs(items, h.photoHost), "OK")
}

func (h *CollectionHandler) Create(c *gin.Context) {
	var req CreateCollectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu bộ sưu tập không hợp lệ", err))
		return
	}

	res, err := h.svc.CreateCollection(c.Request.Context(), service.CreateCollectionInput{
		Name:        req.Name,
		Description: req.Description,
		TagType:     req.TagType,
		Visibility:  req.Visibility,
		BookID:      req.BookID,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.Created(c, toCollectionDTO(res, h.photoHost), "Đã tạo bộ sưu tập")
}

func (h *CollectionHandler) Update(c *gin.Context) {
	var req UpdateCollectionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu cập nhật không hợp lệ", err))
		return
	}

	res, err := h.svc.UpdateCollection(c.Request.Context(), service.UpdateCollectionInput{
		Slug:        c.Param("slug"),
		Visibility:  req.Visibility,
		Description: req.Description,
		BannerURL:   req.BannerURL,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toCollectionDTO(res, h.photoHost), "Đã cập nhật bộ sưu tập")
}

func (h *CollectionHandler) Detail(c *gin.Context) {
	p := httpkit.ParsePagination(c)
	res, err := h.svc.CollectionDetail(c.Request.Context(), c.Param("slug"), c.Query("user_slug"), p)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	items := make([]CollectionBookDTO, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, CollectionBookDTO{
			ID:                  it.Book.ID,
			Slug:                it.Book.Slug,
			ProductKey:          it.Book.ProductKey,
			Name:                it.Book.Name,
			Author:              it.Book.Author,
			CoverImageURL:       mediakit.ResolveURL(h.photoHost, it.Book.CoverImageURL),
			RatingAverage:       it.Book.RatingAverage,
			RatingCount:         it.Book.RatingCount,
			OwnersCount:         it.Book.OwnersCount,
			ProductCollectionID: it.ProductCollectionID,
			VotesCount:          it.VotesCount,
		})
	}

	httpkit.OK(c, CollectionDetailDTO{
		CollectionDTO: toCollectionDTO(res.Collection, h.photoHost),
		Items:         items,
		Meta:          res.Meta,
	}, "OK")
}

func (h *CollectionHandler) ToggleBook(c *gin.Context) {
	var req ToggleBookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("taggable_id không hợp lệ", err))
		return
	}

	res, err := h.svc.ToggleBook(c.Request.Context(), service.ToggleBookInput{
		Slug:         c.Param("slug"),
		TaggableType: req.TaggableType,
		TagType:      req.TagType,
		TaggableID:   req.TaggableID,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, ToggleBookResponseDTO{
		Added:         res.Added,
		BooksCount:    res.BooksCount,
		CoverImageURL: mediakit.ResolveURL(h.photoHost, res.CoverImageURL),
		UserTagID:     res.UserTagID,
	}, "OK")
}
