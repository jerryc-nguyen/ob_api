package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type CreateReviewInput struct {
	BookSlug   string
	ProductKey string
	BookID     *int64
	Title      string
	Content    string
	VoteStar   int32
}

type UpdateReviewInput struct {
	Title    *string
	Content  *string
	VoteStar *int32
}

func (s *Service) CreateReview(ctx context.Context, input CreateReviewInput) (ReviewHydrated, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ReviewHydrated{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	lookupKey := strings.TrimSpace(input.BookSlug)
	if lookupKey == "" {
		lookupKey = strings.TrimSpace(input.ProductKey)
	}
	if lookupKey == "" && input.BookID != nil && *input.BookID > 0 {
		lookupKey = strconv.FormatInt(*input.BookID, 10)
	}
	if lookupKey == "" {
		return ReviewHydrated{}, apperr.NotFound("Không tìm thấy sách", nil)
	}

	book, err := s.bookReader.GetBySlugOrID(ctx, lookupKey)
	if err != nil {
		return ReviewHydrated{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	content := strings.TrimSpace(input.Content)
	if content == "" {
		return ReviewHydrated{}, apperr.Validation("Nội dung review không được để trống", nil)
	}

	var created gen.Review
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		r, err := qtx.CreateReview(ctx, gen.CreateReviewParams{
			UserID:          actor.UserID,
			BookID:          book.ID,
			ProductKey:      book.ProductKey,
			Title:           strings.TrimSpace(input.Title),
			Content:         content,
			ContentHtml:     content,
			VoteStar:        input.VoteStar,
			ConfirmedOrigin: true,
			Status:          "published",
			PublishedAt:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
		})
		if err != nil {
			return err
		}
		created = r

		return s.jobInserter.InsertTx(ctx, tx, contracts.ReviewRatingChangedArgs{
			BookID: book.ID,
		}, &river.InsertOpts{
			Queue: contracts.QueueRating,
			UniqueOpts: river.UniqueOpts{
				ByArgs:   true,
				ByPeriod: 5 * time.Second,
			},
		})
	})
	if err != nil {
		return ReviewHydrated{}, apperr.Internal("Không thể đăng review", err)
	}

	hydrated, err := s.hydrateReviews(ctx, []gen.Review{created})
	if err != nil || len(hydrated) == 0 {
		return ReviewHydrated{Review: created}, err
	}
	return hydrated[0], nil
}

func (s *Service) UpdateReview(ctx context.Context, reviewID int64, input UpdateReviewInput) (ReviewHydrated, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ReviewHydrated{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	existing, err := s.queries.GetActiveReviewByID(ctx, reviewID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ReviewHydrated{}, apperr.NotFound("Không tìm thấy review", err)
		}
		return ReviewHydrated{}, apperr.Internal("Không thể tải review", err)
	}
	if existing.UserID != actor.UserID {
		return ReviewHydrated{}, apperr.Forbidden("Bạn không có quyền sửa review này", nil)
	}

	var updated gen.Review
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		var contentHTML *string
		if input.Content != nil {
			trimmed := strings.TrimSpace(*input.Content)
			if trimmed == "" {
				return apperr.Validation("Nội dung review không được để trống", nil)
			}
			contentHTML = &trimmed
		}

		r, err := qtx.UpdateReview(ctx, gen.UpdateReviewParams{
			ID:          reviewID,
			Title:       input.Title,
			Content:     input.Content,
			ContentHtml: contentHTML,
			VoteStar:    input.VoteStar,
		})
		if err != nil {
			return err
		}
		updated = r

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
		if _, isApp := apperr.As(err); isApp {
			return ReviewHydrated{}, err
		}
		return ReviewHydrated{}, apperr.Internal("Không thể cập nhật review", err)
	}

	hydrated, err := s.hydrateReviews(ctx, []gen.Review{updated})
	if err != nil || len(hydrated) == 0 {
		return ReviewHydrated{Review: updated}, err
	}
	return hydrated[0], nil
}
