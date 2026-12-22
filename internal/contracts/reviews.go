package contracts

import "context"

type BookRatingStats struct {
	Count   int32
	Average float64
}

type ReviewStatsReader interface {
	GetBookRatingStats(ctx context.Context, bookID int64) (BookRatingStats, error)
}
