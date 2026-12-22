package service

import (
	"github.com/jackc/pgx/v5"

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
