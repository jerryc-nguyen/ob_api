package catalog

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type Service struct {
	queries gen.Querier
}

func NewService(queries gen.Querier) *Service {
	return &Service{queries: queries}
}

func (s *Service) ListBooks(ctx context.Context, filter string, p httpkit.Pagination) ([]presenter.BookItem, httpkit.PaginationMeta, error) {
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

	items := make([]presenter.BookItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, presenter.BookItemFromCatalog(r))
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return items, httpkit.PaginationMeta{
		CurrentPage: p.Page,
		TotalPages:  totalPages,
		TotalCount:  total,
	}, nil
}

func (s *Service) GetBookDetail(ctx context.Context, slugOrKey string) (presenter.BookItem, error) {
	if id, convErr := strconv.ParseInt(slugOrKey, 10, 64); convErr == nil && id > 0 {
		b, err := s.queries.GetBookByID(ctx, id)
		if err == nil {
			return presenter.BookItemFromCatalog(b), nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return presenter.BookItem{}, apperr.Internal("Không thể tải chi tiết sách", err)
		}
	}

	b, err := s.queries.GetBookBySlug(ctx, slugOrKey)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return presenter.BookItem{}, apperr.Internal("Không thể tải chi tiết sách", err)
		}
		b, err = s.queries.GetBookByProductKey(ctx, slugOrKey)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return presenter.BookItem{}, apperr.Internal("Không thể tải chi tiết sách", err)
		}
	}
	if err != nil {
		return presenter.BookItem{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	return presenter.BookItemFromCatalog(b), nil
}
