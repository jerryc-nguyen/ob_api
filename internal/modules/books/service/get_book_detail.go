package service

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

func (s *Service) GetBookDetail(ctx context.Context, slugOrKey string) (BookItem, error) {
	b, err := s.queries.GetBookBySlug(ctx, slugOrKey)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return BookItem{}, apperr.Internal("Không thể tải chi tiết sách", err)
		}
		b, err = s.queries.GetBookByProductKey(ctx, slugOrKey)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return BookItem{}, apperr.Internal("Không thể tải chi tiết sách", err)
			}
			if id, convErr := strconv.ParseInt(slugOrKey, 10, 64); convErr == nil && id > 0 {
				b, err = s.queries.GetBookByID(ctx, id)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return BookItem{}, apperr.Internal("Không thể tải chi tiết sách", err)
				}
			}
		}
	}
	if err != nil {
		return BookItem{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	return bookItemFromCatalog(b), nil
}

var _ = gen.Book{}
