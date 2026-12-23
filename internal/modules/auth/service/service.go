package service

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/auth/store/gen"
	"ob_v2/api/internal/platform/db"
)

type TxQuerierFn func(tx pgx.Tx) gen.Querier

type AuthResult struct {
	Token string
	User  gen.User
}

type Service struct {
	queries       gen.Querier
	withTxQueries TxQuerierFn
	txMgr         db.TxManager
	riverClient   *river.Client[pgx.Tx]
	jwt           *JWTService
	oauthVerifier OAuthVerifier
	appEnv        string
}

func New(
	queries gen.Querier,
	withTxQueries TxQuerierFn,
	txMgr db.TxManager,
	jwt *JWTService,
	oauthVerifier OAuthVerifier,
	appEnv string,
) *Service {
	return &Service{
		queries:       queries,
		withTxQueries: withTxQueries,
		txMgr:         txMgr,
		jwt:           jwt,
		oauthVerifier: oauthVerifier,
		appEnv:        appEnv,
	}
}

func (s *Service) SetRiverClient(client *river.Client[pgx.Tx]) {
	s.riverClient = client
}

func (s *Service) enqueueSearchUpsert(ctx context.Context, tx pgx.Tx, u gen.User) error {
	if s.riverClient == nil || tx == nil {
		return nil
	}
	_, err := s.riverClient.InsertTx(ctx, tx, contracts.SearchDocUpsertArgs{
		EntityType:      "user",
		EntityID:        u.ID,
		Slug:            u.Slug,
		Title:           u.Name,
		Subtitle:        u.Slug,
		PopularityScore: u.AvailableBooksCount,
	}, &river.InsertOpts{Queue: contracts.QueueSearchIndex})
	return err
}
