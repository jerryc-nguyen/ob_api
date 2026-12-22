package service

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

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
		return s.jobInserter.InsertTx(ctx, tx, contracts.ReviewRatingChangedArgs{
			BookID: existing.BookID,
		}, &river.InsertOpts{
			Queue: contracts.QueueRating,
			UniqueOpts: river.UniqueOpts{
				ByArgs:   true,
				ByPeriod: 5 * time.Second,
			},
		})
	})
	if err != nil {
		return apperr.Internal("Không thể xóa review", err)
	}
	return nil
}
