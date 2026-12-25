package library

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type UpdateMyBookInput struct {
	Name        *string
	Author      *string
	Description *string
}

func (s *Service) UpdateMyBook(ctx context.Context, userBookID int64, input UpdateMyBookInput) (presenter.BookItem, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return presenter.BookItem{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	row, err := s.queries.GetActiveUserBookByID(ctx, userBookID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return presenter.BookItem{}, apperr.NotFound("Không tìm thấy sách", err)
		}
		return presenter.BookItem{}, apperr.Internal("Không thể tải thông tin sách", err)
	}
	if row.UserID != actor.UserID {
		return presenter.BookItem{}, apperr.Forbidden("Bạn không có quyền chỉnh sửa sách này", nil)
	}

	updated, err := s.queries.UpdateUserBookCustomFields(ctx, gen.UpdateUserBookCustomFieldsParams{
		ID:                userBookID,
		CustomName:        input.Name,
		CustomAuthor:      input.Author,
		CustomDescription: input.Description,
	})
	if err != nil {
		return presenter.BookItem{}, apperr.Internal("Không thể cập nhật sách", err)
	}

	var publishedAt *time.Time
	if row.PublishedAt.Valid {
		t := row.PublishedAt.Time
		publishedAt = &t
	}
	return presenter.BookItem{
		ID:                    updated.ID,
		BookID:                row.BookID,
		Slug:                  row.Slug,
		ProductKey:            row.ProductKey,
		SourceKey:             row.SourceKey,
		Name:                  presenter.CoalesceStr(updated.CustomName, row.Name),
		Author:                presenter.CoalesceStr(updated.CustomAuthor, row.Author),
		Isbn13:                row.Isbn13,
		Description:           presenter.CoalesceStr(updated.CustomDescription, row.Description),
		CoverImageURL:         row.CoverImageUrl,
		ImageURLs:             row.ImageUrls,
		Publisher:             row.Publisher,
		Company:               row.Company,
		Translator:            row.Translator,
		PageCount:             row.PageCount,
		Size:                  row.Size,
		CoverType:             row.CoverType,
		PublishedAt:           publishedAt,
		UserUploadedImageURLs: updated.UserUploadedImageUrls,
		RatingAverage:         row.RatingAverage,
		RatingCount:           row.RatingCount,
		OwnerID:               row.UserID,
		OwnersCount:           row.OwnersCount,
		CreatedAt:             updated.CreatedAt.Time,
	}, nil
}
