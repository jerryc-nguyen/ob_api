package worker

import (
	"context"

	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
)

type TaggingVotesUpdater interface {
	UpdateTaggingSortValue1(ctx context.Context, arg gen.UpdateTaggingSortValue1Params) error
}

type SyncBookVotesWorker struct {
	river.WorkerDefaults[contracts.CollectionBookVoteChangedArgs]
	updater TaggingVotesUpdater
}

func NewSyncBookVotesWorker(updater TaggingVotesUpdater) *SyncBookVotesWorker {
	return &SyncBookVotesWorker{updater: updater}
}

func (w *SyncBookVotesWorker) Work(ctx context.Context, job *river.Job[contracts.CollectionBookVoteChangedArgs]) error {
	return w.updater.UpdateTaggingSortValue1(ctx, gen.UpdateTaggingSortValue1Params{
		ID:         job.Args.CollectionBookID,
		SortValue1: job.Args.VotesCount,
	})
}
