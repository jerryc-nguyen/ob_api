package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

func (s *Service) GetReview(ctx context.Context, reviewID int64) (ReviewHydrated, error) {
	row, err := s.queries.GetActiveReviewByID(ctx, reviewID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ReviewHydrated{}, apperr.NotFound("Không tìm thấy bài review", err)
		}
		return ReviewHydrated{}, apperr.Internal("Không thể tải bài review", err)
	}

	hydrated, err := s.hydrateReviews(ctx, []gen.Review{row})
	if err != nil {
		return ReviewHydrated{}, err
	}
	if len(hydrated) == 0 {
		return ReviewHydrated{}, apperr.NotFound("Không tìm thấy bài review", nil)
	}
	return hydrated[0], nil
}

type MyBookReviewResult struct {
	Review *ReviewHydrated
	Draft  *gen.ArticleDraft
}

func (s *Service) GetMyBookReview(ctx context.Context, bookSlug string) (MyBookReviewResult, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return MyBookReviewResult{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	book, err := s.bookReader.GetBySlugOrID(ctx, strings.TrimSpace(bookSlug))
	if err != nil {
		return MyBookReviewResult{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	var res MyBookReviewResult

	row, err := s.queries.GetMyOriginReviewByBook(ctx, gen.GetMyOriginReviewByBookParams{
		UserID: actor.UserID,
		BookID: book.ID,
	})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return MyBookReviewResult{}, apperr.Internal("Không thể tải bài review", err)
		}
	} else {
		hydrated, err := s.hydrateReviews(ctx, []gen.Review{row})
		if err != nil {
			return MyBookReviewResult{}, err
		}
		if len(hydrated) > 0 {
			r := hydrated[0]
			res.Review = &r
		}
	}

	draft, err := s.queries.GetReviewDraftByUserAndBook(ctx, gen.GetReviewDraftByUserAndBookParams{
		UserID: actor.UserID,
		BookID: &book.ID,
	})
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return MyBookReviewResult{}, apperr.Internal("Không thể tải bản nháp", err)
		}
	} else {
		res.Draft = &draft
	}

	return res, nil
}
