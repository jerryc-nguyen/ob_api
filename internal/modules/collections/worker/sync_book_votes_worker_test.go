package worker_test

import (
	"context"
	"testing"

	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/modules/collections/worker"
)

type stubColBookVotesUpdater struct {
	got gen.UpdateCollectionBookVotesCountParams
}

func (s *stubColBookVotesUpdater) UpdateCollectionBookVotesCount(ctx context.Context, arg gen.UpdateCollectionBookVotesCountParams) error {
	s.got = arg
	return nil
}

func TestSyncBookVotesWorker_Work(t *testing.T) {
	updater := &stubColBookVotesUpdater{}
	w := worker.NewSyncBookVotesWorker(updater)

	err := w.Work(context.Background(), &river.Job[contracts.CollectionBookVoteChangedArgs]{
		Args: contracts.CollectionBookVoteChangedArgs{CollectionBookID: 77, VotesCount: 5},
	})
	require.NoError(t, err)
	require.Equal(t, int64(77), updater.got.ID)
	require.Equal(t, int32(5), updater.got.VotesCount)
}
