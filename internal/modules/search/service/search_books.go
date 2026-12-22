package service

import (
	"context"
	"math"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

func (s *Service) SearchBooks(ctx context.Context, rawQuery string, p httpkit.Pagination) ([]contracts.BookSummary, httpkit.PaginationMeta, error) {
	query := NormalizeSearchText(rawQuery)
	if query == "" {
		return []contracts.BookSummary{}, httpkit.PaginationMeta{
			CurrentPage: 1,
			TotalPages:  0,
			TotalCount:  0,
		}, nil
	}

	total, err := s.queries.CountSearchDocumentsByType(ctx, gen.CountSearchDocumentsByTypeParams{
		EntityType: "book",
		Query:      query,
	})
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tìm kiếm sách", err)
	}

	docs, err := s.queries.SearchDocumentsByType(ctx, gen.SearchDocumentsByTypeParams{
		EntityType: "book",
		Query:      query,
		Limit:      int32(p.PerPage),
		Offset:     int32(p.Offset()),
	})
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tìm kiếm sách", err)
	}

	books, err := s.hydrateBooks(ctx, docs)
	if err != nil {
		return nil, httpkit.PaginationMeta{}, err
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return books, httpkit.PaginationMeta{
		CurrentPage: p.Page,
		TotalPages:  totalPages,
		TotalCount:  total,
	}, nil
}

func (s *Service) hydrateBooks(ctx context.Context, docs []gen.SearchDocument) ([]contracts.BookSummary, error) {
	if len(docs) == 0 {
		return []contracts.BookSummary{}, nil
	}

	ids := make([]int64, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.EntityID)
	}

	bookMap, err := s.bookReader.GetByIDs(ctx, ids)
	if err != nil {
		return nil, apperr.Internal("Không thể tải thông tin sách", err)
	}

	out := make([]contracts.BookSummary, 0, len(docs))
	for _, d := range docs {
		if b, ok := bookMap[d.EntityID]; ok {
			out = append(out, b)
		}
	}
	return out, nil
}
