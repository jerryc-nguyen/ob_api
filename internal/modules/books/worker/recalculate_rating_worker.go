package worker

import (
	"context"

	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
)

type BookRatingUpdater interface {
	UpdateBookRating(ctx context.Context, arg gen.UpdateBookRatingParams) (gen.Book, error)
}

type RecalculateRatingWorker struct {
	river.WorkerDefaults[contracts.ReviewRatingChangedArgs]
	updater     BookRatingUpdater
	statsReader contracts.ReviewStatsReader
}

func NewRecalculateRatingWorker(updater BookRatingUpdater, statsReader contracts.ReviewStatsReader) *RecalculateRatingWorker {
	return &RecalculateRatingWorker{
		updater:     updater,
		statsReader: statsReader,
	}
}

func (w *RecalculateRatingWorker) Work(ctx context.Context, job *river.Job[contracts.ReviewRatingChangedArgs]) error {
	stats, err := w.statsReader.GetBookRatingStats(ctx, job.Args.BookID)
	if err != nil {
		return err
	}
	_, err = w.updater.UpdateBookRating(ctx, gen.UpdateBookRatingParams{
		ID:            job.Args.BookID,
		RatingCount:   stats.Count,
		RatingAverage: stats.Average,
	})
	return err
}
