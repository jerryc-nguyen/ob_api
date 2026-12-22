package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type ToggleVoteResult struct {
	Voted      bool
	VotesCount int32
}

func normalizeVotableType(raw string) (string, bool) {
	switch raw {
	case "Post", "ProductReview":
		return "review", true
	case "Comment":
		return "comment", true
	case "ProductCollection":
		return "collection_book", true
	default:
		return "", false
	}
}

func (s *Service) ToggleVote(ctx context.Context, votableType string, votableID int64) (ToggleVoteResult, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ToggleVoteResult{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	targetType, valid := normalizeVotableType(votableType)
	if !valid {
		return ToggleVoteResult{}, apperr.Validation("Loại đối tượng vote không hợp lệ", nil)
	}

	switch targetType {
	case "review":
		if _, err := s.queries.GetActiveReviewByID(ctx, votableID); err != nil {
			return ToggleVoteResult{}, apperr.Validation("Không tìm thấy đối tượng", err)
		}
	case "comment":
		if _, err := s.queries.GetCommentByID(ctx, votableID); err != nil {
			return ToggleVoteResult{}, apperr.Validation("Không tìm thấy đối tượng", err)
		}
	case "collection_book":
		exists, err := s.collectionReader.ExistsCollectionBook(ctx, votableID)
		if err != nil || !exists {
			return ToggleVoteResult{}, apperr.Validation("Không tìm thấy đối tượng", err)
		}
	}

	var res ToggleVoteResult
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		existing, err := qtx.GetVote(ctx, gen.GetVoteParams{
			UserID:     actor.UserID,
			TargetType: targetType,
			TargetID:   votableID,
		})
		if err == nil {
			if err := qtx.DeleteVoteByID(ctx, existing.ID); err != nil {
				return err
			}
			res.Voted = false
		} else if errors.Is(err, pgx.ErrNoRows) {
			if _, err := qtx.CreateVote(ctx, gen.CreateVoteParams{
				UserID:     actor.UserID,
				TargetType: targetType,
				TargetID:   votableID,
			}); err != nil {
				return err
			}
			res.Voted = true
		} else {
			return err
		}

		cnt, err := qtx.CountVotesByTarget(ctx, gen.CountVotesByTargetParams{
			TargetType: targetType,
			TargetID:   votableID,
		})
		if err != nil {
			return err
		}
		res.VotesCount = cnt

		switch targetType {
		case "review":
			return qtx.UpdateReviewCachedVotesUp(ctx, gen.UpdateReviewCachedVotesUpParams{
				ID:            votableID,
				CachedVotesUp: cnt,
			})
		case "comment":
			return qtx.UpdateCommentCachedVotesUp(ctx, gen.UpdateCommentCachedVotesUpParams{
				ID:            votableID,
				CachedVotesUp: cnt,
			})
		case "collection_book":
			return s.jobInserter.InsertTx(ctx, tx, contracts.CollectionBookVoteChangedArgs{
				CollectionBookID: votableID,
				VotesCount:       cnt,
			}, &river.InsertOpts{
				Queue: contracts.QueueDefault,
			})
		}
		return nil
	})
	if err != nil {
		return ToggleVoteResult{}, apperr.Internal("Không thể cập nhật vote", err)
	}

	return res, nil
}
