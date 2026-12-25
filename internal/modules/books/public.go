package books

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type PublicBookReader struct {
	queries gen.Querier
}

func NewPublicBookReader(queries gen.Querier) *PublicBookReader {
	return &PublicBookReader{queries: queries}
}

func (r *PublicBookReader) GetBySlugOrID(ctx context.Context, slugOrID string) (contracts.BookSummary, error) {
	if id, convErr := strconv.ParseInt(slugOrID, 10, 64); convErr == nil && id > 0 {
		b, err := r.queries.GetBookByID(ctx, id)
		if err == nil {
			return toBookSummary(b), nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return contracts.BookSummary{}, err
		}
	}

	b, err := r.queries.GetBookBySlug(ctx, slugOrID)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return contracts.BookSummary{}, err
		}
		b, err = r.queries.GetBookByProductKey(ctx, slugOrID)
	}
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contracts.BookSummary{}, apperr.NotFound("Không tìm thấy sách", err)
		}
		return contracts.BookSummary{}, err
	}
	return toBookSummary(b), nil
}

func (r *PublicBookReader) GetByProductKey(ctx context.Context, productKey string) (contracts.BookSummary, error) {
	b, err := r.queries.GetBookByProductKey(ctx, productKey)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return contracts.BookSummary{}, apperr.NotFound("Không tìm thấy sách", err)
		}
		return contracts.BookSummary{}, err
	}
	return toBookSummary(b), nil
}

func (r *PublicBookReader) GetByIDs(ctx context.Context, ids []int64) (map[int64]contracts.BookSummary, error) {
	if len(ids) == 0 {
		return map[int64]contracts.BookSummary{}, nil
	}
	rows, err := r.queries.GetBooksByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]contracts.BookSummary, len(rows))
	for _, b := range rows {
		out[b.ID] = toBookSummary(b)
	}
	return out, nil
}

func toBookSummary(b gen.Book) contracts.BookSummary {
	return contracts.BookSummary{
		ID:            b.ID,
		Slug:          b.Slug,
		ProductKey:    b.ProductKey,
		Name:          b.Name,
		Author:        b.Author,
		CoverImageURL: b.CoverImageUrl,
		RatingAverage: b.RatingAverage,
		RatingCount:   b.RatingCount,
		OwnersCount:   b.OwnersCount,
	}
}
