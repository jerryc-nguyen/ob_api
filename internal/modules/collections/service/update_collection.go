package service

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type UpdateCollectionInput struct {
	Slug        string
	Visibility  *string
	Description *string
	BannerURL   *string
}

func (s *Service) UpdateCollection(ctx context.Context, input UpdateCollectionInput) (CollectionWithOwner, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return CollectionWithOwner{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	var visPtr *string
	if input.Visibility != nil {
		v := strings.TrimSpace(*input.Visibility)
		if v != "public" && v != "private" {
			return CollectionWithOwner{}, apperr.Validation("Quyền riêng tư không hợp lệ", nil)
		}
		visPtr = &v
	}

	var descPtr *string
	if input.Description != nil {
		d := strings.TrimSpace(*input.Description)
		descPtr = &d
	}

	var bannerPtr *string
	if input.BannerURL != nil {
		b := strings.TrimSpace(*input.BannerURL)
		bannerPtr = &b
	}

	existing, err := s.queries.GetUserTagByUserAndSlug(ctx, gen.GetUserTagByUserAndSlugParams{
		UserID: actor.UserID,
		Slug:   input.Slug,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CollectionWithOwner{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		return CollectionWithOwner{}, apperr.Internal("Không thể tải bộ sưu tập", err)
	}

	tag := gen.Tag{
		ID:        existing.TagID,
		Name:      existing.Name,
		Slug:      existing.Slug,
		TagType:   existing.TagType,
		IsDefault: existing.IsDefault,
	}

	var updatedUT gen.UserTag
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)
		var uErr error
		updatedUT, uErr = qtx.UpdateUserTagMetadata(ctx, gen.UpdateUserTagMetadataParams{
			UserID:      actor.UserID,
			TagID:       existing.TagID,
			Visibility:  visPtr,
			Description: descPtr,
			BannerUrl:   bannerPtr,
		})
		if uErr != nil {
			return uErr
		}
		return s.syncSearchDocument(ctx, tx, tag, updatedUT)
	})
	if err != nil {
		return CollectionWithOwner{}, apperr.Internal("Không thể cập nhật bộ sưu tập", err)
	}

	var ownerPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, actor.UserID); uErr == nil {
		ownerPtr = &u
	}

	return CollectionWithOwner{Tag: tag, UserTag: updatedUT, Owner: ownerPtr}, nil
}
