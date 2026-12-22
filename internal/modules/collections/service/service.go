package service

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/db"
)

type TxQuerierFn func(tx pgx.Tx) gen.Querier

type CollectionWithOwner struct {
	Collection gen.Collection
	Owner      *contracts.UserSummary
}

type Service struct {
	queries       gen.Querier
	withTxQueries TxQuerierFn
	txMgr         db.TxManager
	userReader    contracts.UserReader
	bookReader    contracts.BookReader
	riverClient   *river.Client[pgx.Tx]
}

func New(
	queries gen.Querier,
	withTxQueries TxQuerierFn,
	txMgr db.TxManager,
	userReader contracts.UserReader,
	bookReader contracts.BookReader,
) *Service {
	return &Service{
		queries:       queries,
		withTxQueries: withTxQueries,
		txMgr:         txMgr,
		userReader:    userReader,
		bookReader:    bookReader,
	}
}

func (s *Service) SetRiverClient(client *river.Client[pgx.Tx]) {
	s.riverClient = client
}

func (s *Service) enqueueSearchUpsert(ctx context.Context, tx pgx.Tx, c gen.Collection) error {
	if s.riverClient == nil || tx == nil || c.IsDefault {
		return nil
	}
	_, err := s.riverClient.InsertTx(ctx, tx, contracts.SearchDocUpsertArgs{
		EntityType:      "collection",
		EntityID:        c.ID,
		Slug:            c.Slug,
		Title:           c.Name,
		Body:            c.Description,
		PopularityScore: c.BooksCount,
	}, &river.InsertOpts{Queue: contracts.QueueSearchIndex})
	return err
}
