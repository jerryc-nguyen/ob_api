package service

import (
	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/comments/store/gen"
	"ob_v2/api/internal/platform/db"
)

type TxQuerierFn func(tx pgx.Tx) gen.Querier

type CommentHydrated struct {
	Comment   gen.Comment
	User      *contracts.UserSummary
	Mentions  []contracts.UserSummary
	VotedByMe bool
	IsEdited  bool
}

type CommentThreadHydrated struct {
	CommentHydrated
	Replies []CommentHydrated
}

type Service struct {
	queries       gen.Querier
	withTxQueries TxQuerierFn
	txMgr         db.TxManager
	userReader    contracts.UserMentionReader
	targetHooks   map[string]contracts.CommentTargetHook
}

func New(
	queries gen.Querier,
	withTxQueries TxQuerierFn,
	txMgr db.TxManager,
	userReader contracts.UserMentionReader,
	targetHooks map[string]contracts.CommentTargetHook,
) *Service {
	hooks := make(map[string]contracts.CommentTargetHook, len(targetHooks))
	for k, v := range targetHooks {
		hooks[k] = v
	}
	return &Service{
		queries:       queries,
		withTxQueries: withTxQueries,
		txMgr:         txMgr,
		userReader:    userReader,
		targetHooks:   hooks,
	}
}
