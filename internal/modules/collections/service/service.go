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
	Tag     gen.Tag
	UserTag gen.UserTag
	Owner   *contracts.UserSummary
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

func (s *Service) syncSearchDocument(ctx context.Context, tx pgx.Tx, tag gen.Tag, ut gen.UserTag) error {
	if s.riverClient == nil || tx == nil {
		return nil
	}
	if tag.IsDefault || ut.Visibility != "public" || ut.BooksCount <= 0 {
		_, err := s.riverClient.InsertTx(ctx, tx, contracts.SearchDocDeleteArgs{
			EntityType: "collection",
			EntityID:   ut.ID,
		}, &river.InsertOpts{Queue: contracts.QueueSearchIndex})
		return err
	}
	_, err := s.riverClient.InsertTx(ctx, tx, contracts.SearchDocUpsertArgs{
		EntityType:      "collection",
		EntityID:        ut.ID,
		Slug:            tag.Slug,
		Title:           tag.Name,
		Body:            ut.Description,
		PopularityScore: ut.BooksCount,
	}, &river.InsertOpts{Queue: contracts.QueueSearchIndex})
	return err
}
