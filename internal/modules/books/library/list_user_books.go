package library

import (
	"context"
	"math"
	"strconv"
	"time"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type UserBooksResult struct {
	User  contracts.UserSummary
	Items []presenter.BookItem
	Meta  httpkit.PaginationMeta
}

func (s *Service) ListUserBooks(ctx context.Context, userSlug string, p httpkit.Pagination) (UserBooksResult, error) {
	user, err := s.userReader.GetBySlug(ctx, userSlug)
	if err != nil {
		if id, convErr := strconv.ParseInt(userSlug, 10, 64); convErr == nil && id > 0 {
			user, err = s.userReader.GetByID(ctx, id)
		}
		if err != nil {
			return UserBooksResult{}, apperr.NotFound("Không tìm thấy người dùng", err)
		}
	}

	total, err := s.queries.CountActiveUserBooksByUserID(ctx, user.ID)
	if err != nil {
		return UserBooksResult{}, apperr.Internal("Không thể tải tủ sách", err)
	}

	rows, err := s.queries.ListActiveUserBooksByUserID(ctx, gen.ListActiveUserBooksByUserIDParams{
		UserID: user.ID,
		Limit:  int32(p.PerPage),
		Offset: int32(p.Offset()),
	})
	if err != nil {
		return UserBooksResult{}, apperr.Internal("Không thể tải tủ sách", err)
	}

	items := make([]presenter.BookItem, 0, len(rows))
	for _, r := range rows {
		var publishedAt *time.Time
		if r.PublishedAt.Valid {
			t := r.PublishedAt.Time
			publishedAt = &t
		}
		items = append(items, presenter.BookItem{
			ID:                    r.UserBookID,
			BookID:                r.BookID,
			Slug:                  r.Slug,
			ProductKey:            r.ProductKey,
			SourceKey:             r.SourceKey,
			Name:                  presenter.CoalesceStr(r.CustomName, r.Name),
			Author:                presenter.CoalesceStr(r.CustomAuthor, r.Author),
			Isbn13:                r.Isbn13,
			Description:           presenter.CoalesceStr(r.CustomDescription, r.Description),
			CoverImageURL:         r.CoverImageUrl,
			ImageURLs:             r.ImageUrls,
			Publisher:             r.Publisher,
			Company:               r.Company,
			Translator:            r.Translator,
			PageCount:             r.PageCount,
			Size:                  r.Size,
			CoverType:             r.CoverType,
			PublishedAt:           publishedAt,
			UserUploadedImageURLs: r.UserUploadedImageUrls,
			RatingAverage:         r.RatingAverage,
			RatingCount:           r.RatingCount,
			OwnerID:               r.UserID,
			OwnersCount:           r.OwnersCount,
			CreatedAt:             r.UserBookCreatedAt.Time,
		})
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return UserBooksResult{
		User:  user,
		Items: items,
		Meta: httpkit.PaginationMeta{
			CurrentPage: p.Page,
			TotalPages:  totalPages,
			TotalCount:  total,
		},
	}, nil
}
