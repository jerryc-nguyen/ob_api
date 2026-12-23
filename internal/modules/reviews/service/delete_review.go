package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/apperr"
)

func (s *Service) DeleteReview(ctx context.Context, reviewID int64) error {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	existing, err := s.queries.GetActiveReviewByID(ctx, reviewID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.NotFound("Không tìm thấy review", err)
		}
		return apperr.Internal("Không thể tải review", err)
	}
	if existing.UserID != actor.UserID {
		return apperr.Forbidden("Bạn không có quyền xóa review này", nil)
	}

	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		if _, err := qtx.SoftDeleteReview(ctx, reviewID); err != nil {
			return err
		}
		if existing.Status == "" || existing.Status == "published" {
			return enqueueReviewRatingChanged(ctx, s.jobInserter, tx, existing.BookID)
		}
		return nil
	})
	if err != nil {
		return apperr.Internal("Không thể xóa review", err)
	}
	return nil
}
