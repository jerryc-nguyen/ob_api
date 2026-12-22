package worker_test

import (
	"context"
	"testing"

	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/modules/books/worker"
)

type stubStatsReader struct {
	stats contracts.BookRatingStats
}

func (s stubStatsReader) GetBookRatingStats(ctx context.Context, bookID int64) (contracts.BookRatingStats, error) {
	return s.stats, nil
}

type stubBookRatingUpdater struct {
	got gen.UpdateBookRatingParams
}

func (s *stubBookRatingUpdater) UpdateBookRating(ctx context.Context, arg gen.UpdateBookRatingParams) (gen.Book, error) {
	s.got = arg
	return gen.Book{ID: arg.ID, RatingCount: arg.RatingCount, RatingAverage: arg.RatingAverage}, nil
}

func TestRecalculateRatingWorker_Work(t *testing.T) {
	updater := &stubBookRatingUpdater{}
	w := worker.NewRecalculateRatingWorker(updater, stubStatsReader{
		stats: contracts.BookRatingStats{Count: 4, Average: 4.5},
	})

	err := w.Work(context.Background(), &river.Job[contracts.ReviewRatingChangedArgs]{
		Args: contracts.ReviewRatingChangedArgs{BookID: 10},
	})
	require.NoError(t, err)
	require.Equal(t, int64(10), updater.got.ID)
	require.Equal(t, int32(4), updater.got.RatingCount)
	require.InDelta(t, 4.5, updater.got.RatingAverage, 0.001)
}
