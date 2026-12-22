package service

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/db"
)

type TxQuerierFn func(tx pgx.Tx) gen.Querier

type BookItem struct {
	ID            int64
	BookID        int64
	Slug          string
	ProductKey    string
	Name          string
	Author        string
	Isbn13        *int64
	Description   string
	CoverImageURL string
	RatingAverage float64
	RatingCount   int32
	OwnerID       int64
	OwnersCount   int32
	CreatedAt     time.Time
}

type Service struct {
	queries       gen.Querier
	withTxQueries TxQuerierFn
	txMgr         db.TxManager
	userReader    contracts.UserReader
	riverClient   *river.Client[pgx.Tx]
}

func New(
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
		Body:            b.Description,
		PopularityScore: b.RatingCount,
	}, &river.InsertOpts{Queue: contracts.QueueSearchIndex})
	return err
}

func bookItemFromCatalog(b gen.Book) BookItem {
	return BookItem{
		ID:            b.ID,
		BookID:        b.ID,
		Slug:          b.Slug,
		ProductKey:    b.ProductKey,
		Name:          b.Name,
		Author:        b.Author,
		Isbn13:        b.Isbn13,
		Description:   b.Description,
		CoverImageURL: b.CoverImageUrl,
		RatingAverage: b.RatingAverage,
		RatingCount:   b.RatingCount,
		OwnersCount:   b.OwnersCount,
		CreatedAt:     b.CreatedAt.Time,
	}
}

func coalesceStr(override *string, fallback string) string {
	if override != nil && *override != "" {
		return *override
	}
	return fallback
}
