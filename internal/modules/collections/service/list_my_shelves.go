package service

import (
	"context"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type MyShelfItem struct {
	TagID         int64
	UserTagID     *int64
	Name          string
	Slug          string
	TagType       string
	IsDefault     bool
	Visibility    string
	BooksCount    int32
	CoverImageURL string
	HasBook       bool
}

func (s *Service) ListMyShelves(ctx context.Context, bookID *int64) ([]MyShelfItem, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	defaults, err := s.queries.ListDefaultTags(ctx)
	if err != nil {
		return nil, apperr.Internal("Không thể tải kệ mặc định", err)
	}

	userRows, err := s.queries.ListUserTagsForModal(ctx, actor.UserID)
	if err != nil {
		return nil, apperr.Internal("Không thể tải danh sách bộ sưu tập", err)
	}

	hasBookSet := make(map[int64]bool)
	if bookID != nil && *bookID > 0 {
		actorID := actor.UserID
		tagIDs, err := s.queries.ListTagIDsByTaggerAndItem(ctx, gen.ListTagIDsByTaggerAndItemParams{
			TaggerID:     &actorID,
			TaggableType: "book",
			TaggableID:   *bookID,
		})
		if err != nil {
			return nil, apperr.Internal("Không thể kiểm tra sách đã lưu", err)
		}
		for _, id := range tagIDs {
			hasBookSet[id] = true
		}
	}

	userByTagID := make(map[int64]gen.ListUserTagsForModalRow, len(userRows))
	for _, r := range userRows {
		userByTagID[r.TagID] = r
	}

	out := make([]MyShelfItem, 0, len(defaults)+len(userRows))
	defaultSeen := make(map[int64]bool, len(defaults))

	// 1. Always place the 2 default shelves first
	for _, def := range defaults {
		defaultSeen[def.ID] = true
		item := MyShelfItem{
			TagID:      def.ID,
			Name:       def.Name,
			Slug:       def.Slug,
			TagType:    def.TagType,
			IsDefault:  true,
			Visibility: "public",
			HasBook:    hasBookSet[def.ID],
		}
		if ut, found := userByTagID[def.ID]; found {
			utID := ut.ID
			item.UserTagID = &utID
			item.Visibility = ut.Visibility
			item.BooksCount = ut.BooksCount
			item.CoverImageURL = ut.CoverImageUrl
		}
		out = append(out, item)
	}

	// 2. User's custom shelves/collections ordered by last_used_at DESC
	for _, ut := range userRows {
		if defaultSeen[ut.TagID] {
			continue
		}
		utID := ut.ID
		out = append(out, MyShelfItem{
			TagID:         ut.TagID,
			UserTagID:     &utID,
			Name:          ut.Name,
			Slug:          ut.Slug,
			TagType:       ut.TagType,
			IsDefault:     ut.IsDefault,
			Visibility:    ut.Visibility,
			BooksCount:    ut.BooksCount,
			CoverImageURL: ut.CoverImageUrl,
			HasBook:       hasBookSet[ut.TagID],
		})
	}

	return out, nil
}
