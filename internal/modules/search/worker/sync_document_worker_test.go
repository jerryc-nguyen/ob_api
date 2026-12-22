package worker_test

import (
	"context"
	"testing"

	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/store/gen"
	"ob_v2/api/internal/modules/search/worker"
)

type stubDocStore struct {
	upserted gen.UpsertSearchDocumentParams
	deleted  gen.DeleteSearchDocumentParams
}

func (s *stubDocStore) UpsertSearchDocument(ctx context.Context, arg gen.UpsertSearchDocumentParams) (gen.SearchDocument, error) {
	s.upserted = arg
	return gen.SearchDocument{}, nil
}
func (s *stubDocStore) DeleteSearchDocument(ctx context.Context, arg gen.DeleteSearchDocumentParams) error {
	s.deleted = arg
	return nil
}

func TestSyncDocumentWorkers(t *testing.T) {
	store := &stubDocStore{}
	uw := worker.NewUpsertDocumentWorker(store)
	err := uw.Work(context.Background(), &river.Job[contracts.SearchDocUpsertArgs]{
		Args: contracts.SearchDocUpsertArgs{
			EntityType:      "book",
			EntityID:        5,
			Slug:            "dac-nhan-tam",
			Title:           "Đắc Nhân Tâm",
			Subtitle:        "Dale Carnegie",
			PopularityScore: 10,
		},
	})
	require.NoError(t, err)
	require.Equal(t, "dac nhan tam dale carnegie", store.upserted.SearchText)

	dw := worker.NewDeleteDocumentWorker(store)
	err = dw.Work(context.Background(), &river.Job[contracts.SearchDocDeleteArgs]{
		Args: contracts.SearchDocDeleteArgs{EntityType: "book", EntityID: 5},
	})
	require.NoError(t, err)
	require.Equal(t, int64(5), store.deleted.EntityID)
}
