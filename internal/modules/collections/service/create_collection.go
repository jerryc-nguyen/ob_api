package service

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/db"
)

type CreateCollectionInput struct {
	Name        string
	Description string
	TagType     string
	Visibility  string
	BookID      *int64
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

	tagType := strings.TrimSpace(input.TagType)
	if tagType == "" {
		tagType = "collection"
	}

	visibility := strings.TrimSpace(input.Visibility)
	if visibility == "" {
		visibility = "public"
	}
	if visibility != "public" && visibility != "private" {
		return CollectionWithOwner{}, apperr.Validation("Quyền riêng tư không hợp lệ", nil)
	}

	slug := NormalizeTagSlug(name)
	if _, err := s.queries.GetDefaultTagBySlug(ctx, slug); err == nil {
		return CollectionWithOwner{}, apperr.Conflict("Kệ mặc định này đã có sẵn, bạn có thể chọn trực tiếp trong danh sách", nil)
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return CollectionWithOwner{}, apperr.Internal("Không thể kiểm tra tên bộ sưu tập", err)
	}

	var book *contracts.BookSummary
	if input.BookID != nil && *input.BookID > 0 {
		b, err := s.bookReader.GetBySlugOrID(ctx, strconv.FormatInt(*input.BookID, 10))
		if err != nil {
			return CollectionWithOwner{}, apperr.NotFound("Không tìm thấy sách", err)
		}
		book = &b
	}

	var (
		tag     gen.Tag
		userTag gen.UserTag
	)
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		var err error
		tag, err = qtx.UpsertTag(ctx, gen.UpsertTagParams{
			Name:    name,
			Slug:    slug,
			TagType: tagType,
		})
		if err != nil {
			return apperr.Internal("Không thể tạo tag", err)
		}

		userTag, err = qtx.CreateUserTag(ctx, gen.CreateUserTagParams{
			UserID:      actor.UserID,
			TagID:       tag.ID,
			Visibility:  visibility,
			Description: strings.TrimSpace(input.Description),
		})
		if err != nil {
			if db.IsUniqueViolation(err) {
				return apperr.Conflict("Bạn đã có bộ sưu tập này rồi", err)
			}
			return apperr.Internal("Không thể tạo bộ sưu tập", err)
		}

		if book != nil {
			utID := userTag.ID
			actorID := actor.UserID
			if _, err := qtx.CreateTagging(ctx, gen.CreateTaggingParams{
				TagID:        tag.ID,
				UserTagID:    &utID,
				TaggableType: "book",
				TaggableID:   book.ID,
				TaggerID:     &actorID,
				Context:      tag.TagType,
			}); err != nil {
				return apperr.Internal("Không thể lưu sách vào bộ sưu tập", err)
			}

			userTag, err = qtx.SyncUserTagStats(ctx, gen.SyncUserTagStatsParams{
				UserTagID:     &userTag.ID,
				CoverImageUrl: book.CoverImageURL,
				TouchLastUsed: true,
			})
			if err != nil {
				return apperr.Internal("Không thể cập nhật thống kê bộ sưu tập", err)
			}

			tag, err = qtx.SyncTagTaggingsCount(ctx, tag.ID)
			if err != nil {
				return apperr.Internal("Không thể cập nhật thống kê tag", err)
			}

			if err := s.syncSearchDocument(ctx, tx, tag, userTag); err != nil {
				return apperr.Internal("Không thể cập nhật tìm kiếm", err)
			}
		}
		return nil
	})
	if err != nil {
		return CollectionWithOwner{}, err
	}

	var ownerPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, actor.UserID); uErr == nil {
		ownerPtr = &u
	}

	return CollectionWithOwner{Tag: tag, UserTag: userTag, Owner: ownerPtr}, nil
}
