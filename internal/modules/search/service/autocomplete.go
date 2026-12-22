package service

import (
	"context"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type AutocompleteResult struct {
	Books       []contracts.BookSummary
	Collections []contracts.CollectionSummary
}

func (s *Service) Autocomplete(ctx context.Context, rawQuery string) (AutocompleteResult, error) {
	query := NormalizeSearchText(rawQuery)
	if query == "" {
		return AutocompleteResult{
			Books:       []contracts.BookSummary{},
			Collections: []contracts.CollectionSummary{},
		}, nil
	}

	bookDocs, err := s.queries.SearchDocumentsByType(ctx, gen.SearchDocumentsByTypeParams{
		EntityType: "book",
		Query:      query,
		Limit:      5,
		Offset:     0,
	})
	if err != nil {
		return AutocompleteResult{}, apperr.Internal("Không thể gợi ý sách", err)
	}

	books, err := s.hydrateBooks(ctx, bookDocs)
	if err != nil {
		return AutocompleteResult{}, err
	}

	colDocs, err := s.queries.SearchDocumentsByType(ctx, gen.SearchDocumentsByTypeParams{
		EntityType: "collection",
		Query:      query,
		Limit:      3,
		Offset:     0,
	})
	if err != nil {
		return AutocompleteResult{}, apperr.Internal("Không thể gợi ý bộ sưu tập", err)
	}

	cols := make([]contracts.CollectionSummary, 0, len(colDocs))
	for _, d := range colDocs {
		cols = append(cols, contracts.CollectionSummary{
			ID:         d.EntityID,
			Name:       d.Title,
			Slug:       d.Slug,
			BooksCount: d.PopularityScore,
		})
	}

	return AutocompleteResult{
		Books:       books,
		Collections: cols,
	}, nil
}
