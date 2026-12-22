package contracts

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// CommentTargetHook lets any domain module (reviews, books, collections, etc.)
// plug into the polymorphic comments module without cross-module imports.
type CommentTargetHook interface {
	Exists(ctx context.Context, targetID int64) (bool, error)
	SyncCountTx(ctx context.Context, tx pgx.Tx, targetID int64) error
}

// UserMentionReader extends UserReader with user search and slug lookup for @mentions.
type UserMentionReader interface {
	UserReader
	SearchByQuery(ctx context.Context, query string, limit int32) ([]UserSummary, error)
	GetBySlugs(ctx context.Context, slugs []string) (map[string]UserSummary, error)
}
