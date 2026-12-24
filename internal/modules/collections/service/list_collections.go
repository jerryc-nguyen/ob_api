package service

import (
	"context"
	"math"
	"strings"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

func (s *Service) ListCollections(ctx context.Context, userSlug, tagType string, p httpkit.Pagination) ([]CollectionWithOwner, httpkit.PaginationMeta, error) {
	limit := int32(p.PerPage)
	offset := int32(p.Offset())
	cleanType := strings.TrimSpace(tagType)

	var (
		out   []CollectionWithOwner
		total int64
		err   error
	)

	if slug := strings.TrimSpace(userSlug); slug != "" {
		user, uErr := s.userReader.GetBySlug(ctx, slug)
		if uErr != nil {
			return []CollectionWithOwner{}, httpkit.PaginationMeta{
				CurrentPage: p.Page,
				TotalPages:  0,
				TotalCount:  0,
			}, nil
		}

		actor, ok := contracts.ActorFromContext(ctx)
		includePrivate := ok && actor.UserID == user.ID

		total, err = s.queries.CountUserTagsByUserID(ctx, gen.CountUserTagsByUserIDParams{
			UserID:         user.ID,
			IncludePrivate: includePrivate,
			TagType:        cleanType,
		})
		if err == nil {
			rows, rErr := s.queries.ListUserTagsByUserID(ctx, gen.ListUserTagsByUserIDParams{
				UserID:         user.ID,
				IncludePrivate: includePrivate,
				TagType:        cleanType,
				Limit:          limit,
				Offset:         offset,
			})
			err = rErr
			if err == nil {
				ownerCopy := user
				out = make([]CollectionWithOwner, 0, len(rows))
				for _, r := range rows {
					out = append(out, CollectionWithOwner{
						Tag: gen.Tag{
							ID:        r.TagID,
							Name:      r.Name,
							Slug:      r.Slug,
							TagType:   r.TagType,
							IsDefault: r.IsDefault,
						},
						UserTag: gen.UserTag{
							ID:            r.ID,
							UserID:        r.UserID,
							TagID:         r.TagID,
							Visibility:    r.Visibility,
							Description:   r.Description,
							BannerUrl:     r.BannerUrl,
							CoverImageUrl: r.CoverImageUrl,
							BooksCount:    r.BooksCount,
							LastUsedAt:    r.LastUsedAt,
							CreatedAt:     r.CreatedAt,
							UpdatedAt:     r.UpdatedAt,
						},
						Owner: &ownerCopy,
					})
				}
			}
		}
	} else {
		total, err = s.queries.CountPublicUserTags(ctx, cleanType)
		if err == nil {
			rows, rErr := s.queries.ListPublicUserTags(ctx, gen.ListPublicUserTagsParams{
				TagType: cleanType,
				Limit:   limit,
				Offset:  offset,
			})
			err = rErr
			if err == nil {
				ownerIDs := make([]int64, 0, len(rows))
				seen := make(map[int64]struct{}, len(rows))
				for _, r := range rows {
					if r.UserID > 0 {
						if _, ok := seen[r.UserID]; !ok {
							seen[r.UserID] = struct{}{}
							ownerIDs = append(ownerIDs, r.UserID)
						}
					}
				}
				ownersMap, uErr := s.userReader.GetByIDs(ctx, ownerIDs)
				if uErr != nil {
					return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải thông tin chủ sở hữu", uErr)
				}
				out = make([]CollectionWithOwner, 0, len(rows))
				for _, r := range rows {
					var ownerPtr *contracts.UserSummary
					if u, ok := ownersMap[r.UserID]; ok {
						uCopy := u
						ownerPtr = &uCopy
					}
					out = append(out, CollectionWithOwner{
						Tag: gen.Tag{
							ID:        r.TagID,
							Name:      r.Name,
							Slug:      r.Slug,
							TagType:   r.TagType,
							IsDefault: r.IsDefault,
						},
						UserTag: gen.UserTag{
							ID:            r.ID,
							UserID:        r.UserID,
							TagID:         r.TagID,
							Visibility:    r.Visibility,
							Description:   r.Description,
							BannerUrl:     r.BannerUrl,
							CoverImageUrl: r.CoverImageUrl,
							BooksCount:    r.BooksCount,
							LastUsedAt:    r.LastUsedAt,
							CreatedAt:     r.CreatedAt,
							UpdatedAt:     r.UpdatedAt,
						},
						Owner: ownerPtr,
					})
				}
			}
		}
	}

	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải danh sách bộ sưu tập", err)
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return out, httpkit.PaginationMeta{
		CurrentPage: p.Page,
		TotalPages:  totalPages,
		TotalCount:  total,
	}, nil
}
