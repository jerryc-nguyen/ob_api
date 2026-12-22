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

func (s *Service) ListCollections(ctx context.Context, userSlug string, p httpkit.Pagination) ([]CollectionWithOwner, httpkit.PaginationMeta, error) {
	limit := int32(p.PerPage)
	offset := int32(p.Offset())

	var (
		rows  []gen.Collection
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
		total, err = s.queries.CountCollectionsByOwnerID(ctx, user.ID)
		if err == nil {
			rows, err = s.queries.ListCollectionsByOwnerID(ctx, gen.ListCollectionsByOwnerIDParams{
				OwnerID: user.ID,
				Limit:   limit,
				Offset:  offset,
			})
		}
	} else {
		total, err = s.queries.CountPublicCollections(ctx)
		if err == nil {
			rows, err = s.queries.ListPublicCollections(ctx, gen.ListPublicCollectionsParams{
				Limit:  limit,
				Offset: offset,
			})
		}
	}
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải danh sách bộ sưu tập", err)
	}

	ownerIDs := make([]int64, 0, len(rows))
	seen := make(map[int64]struct{}, len(rows))
	for _, r := range rows {
		if r.OwnerID > 0 {
			if _, ok := seen[r.OwnerID]; !ok {
				seen[r.OwnerID] = struct{}{}
				ownerIDs = append(ownerIDs, r.OwnerID)
			}
		}
	}

	ownersMap, err := s.userReader.GetByIDs(ctx, ownerIDs)
	if err != nil {
		return nil, httpkit.PaginationMeta{}, apperr.Internal("Không thể tải thông tin chủ sở hữu", err)
	}

	out := make([]CollectionWithOwner, 0, len(rows))
	for _, r := range rows {
		var ownerPtr *contracts.UserSummary
		if u, ok := ownersMap[r.OwnerID]; ok {
			uCopy := u
			ownerPtr = &uCopy
		}
		out = append(out, CollectionWithOwner{Collection: r, Owner: ownerPtr})
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return out, httpkit.PaginationMeta{
		CurrentPage: p.Page,
		TotalPages:  totalPages,
		TotalCount:  total,
	}, nil
}
