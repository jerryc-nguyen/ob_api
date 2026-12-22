package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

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
