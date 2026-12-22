package worker

import (
	"context"

	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
)

type CollectionBookVotesUpdater interface {
	UpdateCollectionBookVotesCount(ctx context.Context, arg gen.UpdateCollectionBookVotesCountParams) error
}

type SyncBookVotesWorker struct {
	river.WorkerDefaults[contracts.CollectionBookVoteChangedArgs]
	updater CollectionBookVotesUpdater
}

func NewSyncBookVotesWorker(updater CollectionBookVotesUpdater) *SyncBookVotesWorker {
	return &SyncBookVotesWorker{updater: updater}
}

func (w *SyncBookVotesWorker) Work(ctx context.Context, job *river.Job[contracts.CollectionBookVoteChangedArgs]) error {
	return w.updater.UpdateCollectionBookVotesCount(ctx, gen.UpdateCollectionBookVotesCountParams{
		ID:         job.Args.CollectionBookID,
		VotesCount: job.Args.VotesCount,
	})
}
