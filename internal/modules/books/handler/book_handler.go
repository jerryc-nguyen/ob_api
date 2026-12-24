package handler

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/sanitizer"
)

type BookService interface {
	ListBooks(ctx context.Context, filter string, p httpkit.Pagination) ([]service.BookItem, httpkit.PaginationMeta, error)
	GetBookDetail(ctx context.Context, slugOrKey string) (service.BookItem, error)
	ListUserBooks(ctx context.Context, userSlug string, p httpkit.Pagination) (service.UserBooksResult, error)
}

type BookHandler struct {
	svc               BookService
	collectionReader  contracts.CollectionReader
	reviewStatsReader contracts.ReviewStatsReader
	photoReader       contracts.PhotoReader
	photoHost         string
	san               *sanitizer.Sanitizer
	log               *slog.Logger
}

func NewBookHandler(svc BookService, san *sanitizer.Sanitizer, log *slog.Logger) *BookHandler {
	return &BookHandler{svc: svc, san: san, log: log}
}

func (h *BookHandler) SetCollectionReader(cr contracts.CollectionReader) {
	h.collectionReader = cr
}

func (h *BookHandler) SetReviewStatsReader(rr contracts.ReviewStatsReader) {
	h.reviewStatsReader = rr
}

func (h *BookHandler) SetPhotoReader(pr contracts.PhotoReader) {
	h.photoReader = pr
}

func (h *BookHandler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *BookHandler) List(c *gin.Context) {
	var q ListBooksQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Bộ lọc không hợp lệ", err))
		return
	}

	p := httpkit.ParsePagination(c)
	items, meta, err := h.svc.ListBooks(c.Request.Context(), q.Filter, p)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, httpkit.PaginatedData[BookDTO]{
		Items: toBookDTOs(items, h.san, h.photoHost),
		Meta:  meta,
	}, "OK")
}

func (h *BookHandler) Detail(c *gin.Context) {
	item, err := h.svc.GetBookDetail(c.Request.Context(), c.Param("slug"))
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	cols := []CollectionSummaryDTO{}
	if h.collectionReader != nil {
		if summaries, cErr := h.collectionReader.ListByBookID(c.Request.Context(), item.BookID, 10); cErr == nil {
			for _, cs := range summaries {
				cols = append(cols, CollectionSummaryDTO{
					ID:         cs.ID,
					Name:       cs.Name,
					Slug:       cs.Slug,
					OwnerSlug:  cs.OwnerSlug,
					BooksCount: cs.BooksCount,
				})
			}
		}
	}

	var reviewsCount int64
	if h.reviewStatsReader != nil {
		if stats, sErr := h.reviewStatsReader.GetBookRatingStats(c.Request.Context(), item.BookID); sErr == nil {
			reviewsCount = int64(stats.Count)
		}
	}

	bookPhotos := []contracts.PhotoDTO{}
	if h.photoReader != nil {
		if rawPhotos, pErr := h.photoReader.ListByAttachable(c.Request.Context(), "book", item.BookID); pErr == nil {
			bookPhotos = mediakit.ToPhotoDTOs(h.photoHost, rawPhotos)
		}
	}

	httpkit.OK(c, BookDetailDTO{
		BookDTO:      toBookDTO(item, h.san, h.photoHost),
		ReviewsCount: reviewsCount,
		Collections:  cols,
		Photos:       bookPhotos,
	}, "OK")
}

func (h *BookHandler) UserBooks(c *gin.Context) {
	p := httpkit.ParsePagination(c)
	res, err := h.svc.ListUserBooks(c.Request.Context(), c.Param("slug"), p)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, UserBooksDTO{
		User:  toUserProfileDTO(res.User, h.photoHost),
		Items: toBookDTOs(res.Items, h.san, h.photoHost),
		Meta:  res.Meta,
	}, "OK")
}
