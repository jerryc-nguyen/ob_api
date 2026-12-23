package service

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/db"
)

type TxQuerierFn func(tx pgx.Tx) gen.Querier

type JobInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error
}

type RiverJobInserter struct {
	client *river.Client[pgx.Tx]
}

func NewRiverJobInserter(client *river.Client[pgx.Tx]) *RiverJobInserter {
	return &RiverJobInserter{client: client}
}

func (r *RiverJobInserter) InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) error {
	_, err := r.client.InsertTx(ctx, tx, args, opts)
	return err
}

type CommentHydrated struct {
	Comment gen.Comment
	User    *contracts.UserSummary
}

type ReviewHydrated struct {
	Review   gen.Review
	User     *contracts.UserSummary
	Book     *contracts.BookSummary
	Comments []CommentHydrated
}

type Service struct {
	queries          gen.Querier
	withTxQueries    TxQuerierFn
	txMgr            db.TxManager
	jobInserter      JobInserter
	userReader       contracts.UserReader
	bookReader       contracts.BookReader
	collectionReader contracts.CollectionReader
	uploadTracker    contracts.UploadTracker
}

func New(
	queries gen.Querier,
	withTxQueries TxQuerierFn,
	txMgr db.TxManager,
	jobInserter JobInserter,
	userReader contracts.UserReader,
	bookReader contracts.BookReader,
	collectionReader contracts.CollectionReader,
) *Service {
	return &Service{
		queries:          queries,
		withTxQueries:    withTxQueries,
		txMgr:            txMgr,
		jobInserter:      jobInserter,
		userReader:       userReader,
		bookReader:       bookReader,
		collectionReader: collectionReader,
	}
}

func (s *Service) SetUploadTracker(ut contracts.UploadTracker) {
	s.uploadTracker = ut
}
