package reviews

import (
	"context"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/store/gen"
)

type PublicStatsReader struct {
	queries gen.Querier
}

func NewPublicStatsReader(queries gen.Querier) *PublicStatsReader {
	return &PublicStatsReader{queries: queries}
}

func (r *PublicStatsReader) GetBookRatingStats(ctx context.Context, bookID int64) (contracts.BookRatingStats, error) {
	row, err := r.queries.GetBookRatingStats(ctx, bookID)
	if err != nil {
		return contracts.BookRatingStats{}, err
	}
	return contracts.BookRatingStats{
		Count:   row.TotalCount,
		Average: row.AvgRating,
	}, nil
}
