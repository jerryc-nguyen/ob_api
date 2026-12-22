package service

import (
	"context"
	"strings"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type CreateCollectionInput struct {
	Name           string
	Description    string
	CollectionType string
}

func (s *Service) CreateCollection(ctx context.Context, input CreateCollectionInput) (CollectionWithOwner, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return CollectionWithOwner{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	name := strings.TrimSpace(input.Name)
	if len([]rune(name)) < 2 || len([]rune(name)) > 100 {
		return CollectionWithOwner{}, apperr.Validation("Tên bộ sưu tập phải từ 2 đến 100 ký tự", nil)
	}

	colType := strings.TrimSpace(input.CollectionType)
	if colType == "" {
		colType = "collection"
	}

	col, err := s.queries.CreateCollection(ctx, gen.CreateCollectionParams{
		OwnerID:        actor.UserID,
		Name:           name,
		Slug:           generateCollectionSlug(name),
		Description:    strings.TrimSpace(input.Description),
		CollectionType: colType,
		IsDefault:      false,
	})
	if err != nil {
		return CollectionWithOwner{}, apperr.Internal("Không thể tạo bộ sưu tập", err)
	}

	var ownerPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, actor.UserID); uErr == nil {
		ownerPtr = &u
	}

	return CollectionWithOwner{Collection: col, Owner: ownerPtr}, nil
}
