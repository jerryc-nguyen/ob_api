package collections

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
)

type PublicCollectionReader struct {
	queries gen.Querier
}

func NewPublicCollectionReader(queries gen.Querier) *PublicCollectionReader {
	return &PublicCollectionReader{queries: queries}
}

func (r *PublicCollectionReader) ListByBookID(ctx context.Context, bookID int64, limit int32) ([]contracts.CollectionSummary, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.queries.ListCollectionsByBookID(ctx, gen.ListCollectionsByBookIDParams{
		BookID: bookID,
		Limit:  limit,
	})
	if err != nil {
		return nil, err
	}

	out := make([]contracts.CollectionSummary, 0, len(rows))
	for _, c := range rows {
		out = append(out, contracts.CollectionSummary{
			ID:         c.ID,
			Name:       c.Name,
			Slug:       c.Slug,
			BooksCount: c.BooksCount,
		})
	}
	return out, nil
}

func (r *PublicCollectionReader) ExistsCollectionBook(ctx context.Context, id int64) (bool, error) {
	_, err := r.queries.GetCollectionBookByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
