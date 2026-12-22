package service

import (
	"context"
	"math"
	"strings"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type FeedsInput struct {
	Sort       string
	UserSlug   string
	BookSlug   string
	Pagination httpkit.Pagination
}

func (s *Service) Feeds(ctx context.Context, input FeedsInput) ([]ReviewHydrated, httpkit.PaginationMeta, error) {
	var userIDPtr *int64
	if uSlug := strings.TrimSpace(input.UserSlug); uSlug != "" {
		u, err := s.userReader.GetBySlug(ctx, uSlug)
		if err != nil {
			return []ReviewHydrated{}, httpkit.PaginationMeta{
				CurrentPage: input.Pagination.Page,
				TotalPages:  0,
				TotalCount:  0,
			}, nil
		}
		userIDPtr = &u.ID
	}

	var bookIDPtr *int64
	if bSlug := strings.TrimSpace(input.BookSlug); bSlug != "" {
		b, err := s.bookReader.GetBySlugOrID(ctx, bSlug)
		if err != nil {
			return nil, httpkit.PaginationMeta{}, apperr.NotFound("Không tìm thấy sách", err)
		}
		bookIDPtr = &b.ID
	}

	total, err := s.queries.CountReviews(ctx, gen.CountReviewsParams{
		UserID: userIDPtr,
		BookID: bookIDPtr,
	})
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải bảng tin", err)
	}

	limit := int32(input.Pagination.PerPage)
	offset := int32(input.Pagination.Offset())

	var rows []gen.Review
	if input.Sort == "most_favorited" {
		rows, err = s.queries.ListReviewsMostFavorited(ctx, gen.ListReviewsMostFavoritedParams{
			Limit:  limit,
			Offset: offset,
			UserID: userIDPtr,
			BookID: bookIDPtr,
		})
	} else {
		rows, err = s.queries.ListReviewsLatest(ctx, gen.ListReviewsLatestParams{
			Limit:  limit,
			Offset: offset,
			UserID: userIDPtr,
			BookID: bookIDPtr,
		})
	}
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải bảng tin", err)
	}

	hydrated, err := s.hydrateReviews(ctx, rows)
	if err != nil {
		return nil, httpkit.PaginationMeta{}, err
	}

	totalPages := int(math.Ceil(float64(total) / float64(input.Pagination.PerPage)))
	return hydrated, httpkit.PaginationMeta{
		CurrentPage: input.Pagination.Page,
		TotalPages:  totalPages,
		TotalCount:  total,
	}, nil
}

func (s *Service) hydrateReviews(ctx context.Context, rows []gen.Review) ([]ReviewHydrated, error) {
	if len(rows) == 0 {
		return []ReviewHydrated{}, nil
	}

	reviewIDs := make([]int64, 0, len(rows))
	userIDSet := make(map[int64]struct{})
	bookIDSet := make(map[int64]struct{})

	for _, r := range rows {
		reviewIDs = append(reviewIDs, r.ID)
		if r.UserID > 0 {
			userIDSet[r.UserID] = struct{}{}
		}
		if r.BookID > 0 {
			bookIDSet[r.BookID] = struct{}{}
		}
	}

	comments, err := s.queries.ListCommentsByReviewIDs(ctx, reviewIDs)
	if err != nil {
		return nil, apperr.Internal("Không thể tải bình luận", err)
	}
	for _, c := range comments {
		if c.UserID > 0 {
			userIDSet[c.UserID] = struct{}{}
		}
	}

	userIDs := make([]int64, 0, len(userIDSet))
	for id := range userIDSet {
		userIDs = append(userIDs, id)
	}
	bookIDs := make([]int64, 0, len(bookIDSet))
	for id := range bookIDSet {
		bookIDs = append(bookIDs, id)
	}

	usersMap, err := s.userReader.GetByIDs(ctx, userIDs)
	if err != nil {
		return nil, apperr.Internal("Không thể tải thông tin người dùng", err)
	}
	booksMap, err := s.bookReader.GetByIDs(ctx, bookIDs)
	if err != nil {
		return nil, apperr.Internal("Không thể tải thông tin sách", err)
	}

	commentsByReview := make(map[int64][]CommentHydrated)
	for _, c := range comments {
		var uPtr *contracts.UserSummary
		if u, ok := usersMap[c.UserID]; ok {
			uCopy := u
			uPtr = &uCopy
		}
		commentsByReview[c.CommentableID] = append(commentsByReview[c.CommentableID], CommentHydrated{
			Comment: c,
			User:    uPtr,
		})
	}

	out := make([]ReviewHydrated, 0, len(rows))
	for _, r := range rows {
		var uPtr *contracts.UserSummary
		if u, ok := usersMap[r.UserID]; ok {
			uCopy := u
			uPtr = &uCopy
		}
		var bPtr *contracts.BookSummary
		if b, ok := booksMap[r.BookID]; ok {
			bCopy := b
			bPtr = &bCopy
		}
		out = append(out, ReviewHydrated{
			Review:   r,
			User:     uPtr,
			Book:     bPtr,
			Comments: commentsByReview[r.ID],
		})
	}
	return out, nil
}
