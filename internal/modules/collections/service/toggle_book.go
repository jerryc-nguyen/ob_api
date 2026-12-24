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
)

type ToggleBookInput struct {
	Slug         string
	TaggableType string
	TagType      string
	TaggableID   int64
}

type ToggleBookResult struct {
	Added         bool
	BooksCount    int32
	CoverImageURL string
	UserTagID     int64
}

func (s *Service) ToggleBook(ctx context.Context, input ToggleBookInput) (ToggleBookResult, error) {
	actor, ok := contracts.ActorFromContext(ctx)
	if !ok {
		return ToggleBookResult{}, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}

	taggableType := strings.TrimSpace(input.TaggableType)
	if taggableType == "" {
		taggableType = "book"
	}
	if taggableType != "book" {
		return ToggleBookResult{}, apperr.Validation("Loại đối tượng không được hỗ trợ", nil)
	}

	book, err := s.bookReader.GetBySlugOrID(ctx, strconv.FormatInt(input.TaggableID, 10))
	if err != nil {
		return ToggleBookResult{}, apperr.NotFound("Không tìm thấy sách", err)
	}

	var (
		tag           gen.Tag
		existingUT    *gen.UserTag
		defaultVis    = "public"
	)

	utRow, err := s.queries.GetUserTagByUserAndSlug(ctx, gen.GetUserTagByUserAndSlugParams{
		UserID: actor.UserID,
		Slug:   input.Slug,
	})
	if err == nil {
		tag = gen.Tag{
			ID:        utRow.TagID,
			Name:      utRow.Name,
			Slug:      utRow.Slug,
			TagType:   utRow.TagType,
			IsDefault: utRow.IsDefault,
		}
		ut := gen.UserTag{
			ID:            utRow.ID,
			UserID:        utRow.UserID,
			TagID:         utRow.TagID,
			Visibility:    utRow.Visibility,
			Description:   utRow.Description,
			BannerUrl:     utRow.BannerUrl,
			CoverImageUrl: utRow.CoverImageUrl,
			BooksCount:    utRow.BooksCount,
			LastUsedAt:    utRow.LastUsedAt,
			CreatedAt:     utRow.CreatedAt,
			UpdatedAt:     utRow.UpdatedAt,
		}
		existingUT = &ut
	} else if errors.Is(err, pgx.ErrNoRows) {
		defTag, dErr := s.queries.GetDefaultTagBySlug(ctx, input.Slug)
		if dErr != nil {
			if errors.Is(dErr, pgx.ErrNoRows) {
				return ToggleBookResult{}, apperr.NotFound("Không tìm thấy bộ sưu tập", dErr)
			}
			return ToggleBookResult{}, apperr.Internal("Không thể tải bộ sưu tập", dErr)
		}
		tag = defTag
	} else {
		return ToggleBookResult{}, apperr.Internal("Không thể tải bộ sưu tập", err)
	}

	var res ToggleBookResult
	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		var ut gen.UserTag
		if existingUT != nil {
			ut = *existingUT
		} else {
			ut, err = qtx.UpsertUserTag(ctx, gen.UpsertUserTagParams{
				UserID:     actor.UserID,
				TagID:      tag.ID,
				Visibility: defaultVis,
			})
			if err != nil {
				return err
			}
		}

		actorID := actor.UserID
		existingTagging, err := qtx.GetTagging(ctx, gen.GetTaggingParams{
			TagID:        tag.ID,
			TaggableType: taggableType,
			TaggableID:   book.ID,
			TaggerID:     &actorID,
			Context:      tag.TagType,
		})

		coverURL := ut.CoverImageUrl
		touchLastUsed := false

		if err == nil {
			if err := qtx.DeleteTaggingByID(ctx, existingTagging.ID); err != nil {
				return err
			}
			res.Added = false
			utID := ut.ID
			latestBookID, lErr := qtx.GetLatestBookIDByUserTag(ctx, &utID)
			if lErr != nil {
				coverURL = ""
			} else if latestBooks, bErr := s.bookReader.GetByIDs(ctx, []int64{latestBookID}); bErr == nil {
				if lb, ok := latestBooks[latestBookID]; ok {
					coverURL = lb.CoverImageURL
				} else {
					coverURL = ""
				}
			}
		} else if errors.Is(err, pgx.ErrNoRows) {
			utID := ut.ID
			if _, err := qtx.CreateTagging(ctx, gen.CreateTaggingParams{
				TagID:        tag.ID,
				UserTagID:    &utID,
				TaggableType: taggableType,
				TaggableID:   book.ID,
				TaggerID:     &actorID,
				Context:      tag.TagType,
			}); err != nil {
				return err
			}
			res.Added = true
			coverURL = book.CoverImageURL
			touchLastUsed = true
		} else {
			return err
		}

		syncedUT, err := qtx.SyncUserTagStats(ctx, gen.SyncUserTagStatsParams{
			UserTagID:     &ut.ID,
			CoverImageUrl: coverURL,
			TouchLastUsed: touchLastUsed,
		})
		if err != nil {
			return err
		}

		syncedTag, err := qtx.SyncTagTaggingsCount(ctx, tag.ID)
		if err != nil {
			return err
		}

		res.BooksCount = syncedUT.BooksCount
		res.CoverImageURL = syncedUT.CoverImageUrl
		res.UserTagID = syncedUT.ID
		return s.syncSearchDocument(ctx, tx, syncedTag, syncedUT)
	})
	if err != nil {
		return ToggleBookResult{}, apperr.Internal("Không thể cập nhật bộ sưu tập", err)
	}

	return res, nil
}
