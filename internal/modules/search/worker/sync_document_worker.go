package worker

import (
	"context"
	"strings"

	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/search/service"
	"ob_v2/api/internal/modules/search/store/gen"
)

type DocumentStore interface {
	UpsertSearchDocument(ctx context.Context, arg gen.UpsertSearchDocumentParams) (gen.SearchDocument, error)
	DeleteSearchDocument(ctx context.Context, arg gen.DeleteSearchDocumentParams) error
}

type UpsertDocumentWorker struct {
	river.WorkerDefaults[contracts.SearchDocUpsertArgs]
	store DocumentStore
}

func NewUpsertDocumentWorker(store DocumentStore) *UpsertDocumentWorker {
	return &UpsertDocumentWorker{store: store}
}

func (w *UpsertDocumentWorker) Work(ctx context.Context, job *river.Job[contracts.SearchDocUpsertArgs]) error {
	args := job.Args
	searchText := service.NormalizeSearchText(strings.Join([]string{args.Title, args.Subtitle, args.Body}, " "))
	meta := args.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}

	_, err := w.store.UpsertSearchDocument(ctx, gen.UpsertSearchDocumentParams{
		EntityType:      args.EntityType,
		EntityID:        args.EntityID,
		Slug:            args.Slug,
		Title:           args.Title,
		Subtitle:        args.Subtitle,
		Body:            args.Body,
		SearchText:      searchText,
		PopularityScore: args.PopularityScore,
		Metadata:        meta,
	})
	return err
}

type DeleteDocumentWorker struct {
	river.WorkerDefaults[contracts.SearchDocDeleteArgs]
	store DocumentStore
}

func NewDeleteDocumentWorker(store DocumentStore) *DeleteDocumentWorker {
	return &DeleteDocumentWorker{store: store}
}

func (w *DeleteDocumentWorker) Work(ctx context.Context, job *river.Job[contracts.SearchDocDeleteArgs]) error {
	return w.store.DeleteSearchDocument(ctx, gen.DeleteSearchDocumentParams{
		EntityType: job.Args.EntityType,
		EntityID:   job.Args.EntityID,
	})
}
