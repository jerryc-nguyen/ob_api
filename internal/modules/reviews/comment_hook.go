package reviews

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/reviews/store/gen"
)

type ReviewCommentHook struct {
	queries *gen.Queries
}

func NewReviewCommentHook(queries *gen.Queries) *ReviewCommentHook {
	return &ReviewCommentHook{queries: queries}
}

func (h *ReviewCommentHook) Exists(ctx context.Context, targetID int64) (bool, error) {
	_, err := h.queries.GetActiveReviewByID(ctx, targetID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (h *ReviewCommentHook) SyncCountTx(ctx context.Context, tx pgx.Tx, targetID int64) error {
	return h.queries.WithTx(tx).SyncReviewCommentsCount(ctx, targetID)
}
