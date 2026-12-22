package service

import (
	"context"
	"math"

	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

func (s *Service) ListBooks(ctx context.Context, filter string, p httpkit.Pagination) ([]BookItem, httpkit.PaginationMeta, error) {
	limit := int32(p.PerPage)
	offset := int32(p.Offset())

	var (
		rows  []gen.Book
		total int64
		err   error
	)

	switch filter {
	case "trending":
		total, err = s.queries.CountTrendingBooks(ctx)
		if err == nil {
			rows, err = s.queries.ListTrendingBooks(ctx, gen.ListTrendingBooksParams{Limit: limit, Offset: offset})
		}
	case "popular":
		total, err = s.queries.CountPopularBooks(ctx)
		if err == nil {
			rows, err = s.queries.ListPopularBooks(ctx, gen.ListPopularBooksParams{Limit: limit, Offset: offset})
		}
	default:
		total, err = s.queries.CountRecentBooks(ctx)
		if err == nil {
			rows, err = s.queries.ListRecentBooks(ctx, gen.ListRecentBooksParams{Limit: limit, Offset: offset})
		}
	}
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải danh sách sách", err)
	}

	items := make([]BookItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, bookItemFromCatalog(r))
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return items, httpkit.PaginationMeta{
		CurrentPage: p.Page,
		TotalPages:  totalPages,
		TotalCount:  total,
	}, nil
}
