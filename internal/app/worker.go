package app

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	booksgen "ob_v2/api/internal/modules/books/store/gen"
	booksworker "ob_v2/api/internal/modules/books/worker"
	collectionsgen "ob_v2/api/internal/modules/collections/store/gen"
	collectionsworker "ob_v2/api/internal/modules/collections/worker"
	"ob_v2/api/internal/modules/reviews"
	reviewsgen "ob_v2/api/internal/modules/reviews/store/gen"
	searchgen "ob_v2/api/internal/modules/search/store/gen"
	searchworker "ob_v2/api/internal/modules/search/worker"
	"ob_v2/api/internal/platform/queue"
)

func NewWorkerClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()

	reviewsStats := reviews.NewPublicStatsReader(reviewsgen.New(pool))
	river.AddWorker(workers, booksworker.NewRecalculateRatingWorker(booksgen.New(pool), reviewsStats))
	river.AddWorker(workers, collectionsworker.NewSyncBookVotesWorker(collectionsgen.New(pool)))
	searchStore := searchgen.New(pool)
	river.AddWorker(workers, searchworker.NewUpsertDocumentWorker(searchStore))
	river.AddWorker(workers, searchworker.NewDeleteDocumentWorker(searchStore))

	queues := map[string]river.QueueConfig{
		contracts.QueueDefault:     {MaxWorkers: 5},
		contracts.QueueRating:      {MaxWorkers: 5},
		contracts.QueueSearchIndex: {MaxWorkers: 5},
	}
	return queue.NewWorkerClient(pool, workers, queues)
}
