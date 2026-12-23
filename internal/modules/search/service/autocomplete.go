package service

import (
	"context"
	"strings"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type AutocompleteResult struct {
	Books []contracts.BookSummary
	Users []contracts.UserSummary
}

func (s *Service) Autocomplete(ctx context.Context, rawQuery string) (AutocompleteResult, error) {
	trimmed := strings.TrimSpace(rawQuery)
	usersOnly := strings.HasPrefix(trimmed, "@")
	if usersOnly {
		trimmed = strings.TrimPrefix(trimmed, "@")
	}

	query := NormalizeSearchText(trimmed)
	if query == "" {
		return AutocompleteResult{
			Books: []contracts.BookSummary{},
			Users: []contracts.UserSummary{},
		}, nil
	}

	books := []contracts.BookSummary{}
	if !usersOnly {
		bookDocs, err := s.queries.SearchDocumentsByType(ctx, gen.SearchDocumentsByTypeParams{
			EntityType: "book",
			Query:      query,
			Limit:      5,
			Offset:     0,
		})
		if err != nil {
			return AutocompleteResult{}, apperr.Internal("Không thể gợi ý sách", err)
		}

		books, err = s.hydrateBooks(ctx, bookDocs)
		if err != nil {
			return AutocompleteResult{}, err
		}
	}

	userDocs, err := s.queries.SearchDocumentsByType(ctx, gen.SearchDocumentsByTypeParams{
		EntityType: "user",
		Query:      query,
		Limit:      5,
		Offset:     0,
	})
	if err != nil {
		return AutocompleteResult{}, apperr.Internal("Không thể gợi ý người dùng", err)
	}

	users, err := s.hydrateUsers(ctx, userDocs)
	if err != nil {
		return AutocompleteResult{}, err
	}

	return AutocompleteResult{
		Books: books,
		Users: users,
	}, nil
}

func (s *Service) hydrateUsers(ctx context.Context, docs []gen.SearchDocument) ([]contracts.UserSummary, error) {
	if len(docs) == 0 || s.userReader == nil {
		return []contracts.UserSummary{}, nil
	}

	ids := make([]int64, 0, len(docs))
	for _, d := range docs {
		ids = append(ids, d.EntityID)
	}

	userMap, err := s.userReader.GetByIDs(ctx, ids)
	if err != nil {
		return nil, apperr.Internal("Không thể tải thông tin người dùng", err)
	}

	out := make([]contracts.UserSummary, 0, len(docs))
	for _, d := range docs {
		if u, ok := userMap[d.EntityID]; ok {
			out = append(out, u)
		}
	}
	return out, nil
}
