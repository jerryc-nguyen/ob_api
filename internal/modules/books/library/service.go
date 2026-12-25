package library

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/db"
)

type TxQuerierFn func(tx pgx.Tx) gen.Querier

type Service struct {
	queries          gen.Querier
	withTxQueries    TxQuerierFn
	txMgr            db.TxManager
	userReader       contracts.UserReader
	shelfBookRemover contracts.ShelfBookRemover
	riverClient      *river.Client[pgx.Tx]
}

func NewService(
	queries gen.Querier,
	withTxQueries TxQuerierFn,
	txMgr db.TxManager,
	userReader contracts.UserReader,
) *Service {
	return &Service{
		queries:       queries,
		withTxQueries: withTxQueries,
		txMgr:         txMgr,
		userReader:    userReader,
	}
}

func (s *Service) SetRiverClient(client *river.Client[pgx.Tx]) {
	s.riverClient = client
}

func (s *Service) SetShelfBookRemover(remover contracts.ShelfBookRemover) {
	s.shelfBookRemover = remover
}

func (s *Service) enqueueSearchUpsert(ctx context.Context, tx pgx.Tx, b gen.Book) error {
	if s.riverClient == nil || tx == nil {
		return nil
	}
	_, err := s.riverClient.InsertTx(ctx, tx, contracts.SearchDocUpsertArgs{
		EntityType:      "book",
		EntityID:        b.ID,
		Slug:            b.Slug,
		Title:           b.Name,
		Subtitle:        b.Author,
		PopularityScore: b.RatingCount,
	}, &river.InsertOpts{Queue: contracts.QueueSearchIndex})
	return err
}
