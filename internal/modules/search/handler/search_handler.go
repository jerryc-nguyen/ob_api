package handler

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/service"
	"ob_v2/api/internal/platform/httpkit"
)

type SearchService interface {
	SearchBooks(ctx context.Context, rawQuery string, p httpkit.Pagination) ([]contracts.BookSummary, httpkit.PaginationMeta, error)
	Autocomplete(ctx context.Context, rawQuery string) (service.AutocompleteResult, error)
}

type SearchHandler struct {
	svc       SearchService
	photoHost string
	log       *slog.Logger
}

func NewSearchHandler(svc SearchService, log *slog.Logger) *SearchHandler {
	return &SearchHandler{svc: svc, log: log}
}

func (h *SearchHandler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *SearchHandler) Books(c *gin.Context) {
	p := httpkit.ParsePagination(c)
	books, meta, err := h.svc.SearchBooks(c.Request.Context(), c.Query("q"), p)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, httpkit.PaginatedData[SearchBookDTO]{
		Items: toSearchBookDTOs(books, h.photoHost),
		Meta:  meta,
	}, "OK")
}

func (h *SearchHandler) Autocomplete(c *gin.Context) {
	res, err := h.svc.Autocomplete(c.Request.Context(), c.Query("q"))
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, AutocompleteDTO{
		Books:       toSearchBookDTOs(res.Books, h.photoHost),
		Collections: toSearchCollectionDTOs(res.Collections),
	}, "OK")
}
