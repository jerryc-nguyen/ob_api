package service

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/tags/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

// RemoveBookFromAllUserShelves deletes all book taggings created by userID for bookID
// and synchronously recalculates shelf counts, cover images, and search documents.
func (s *Service) RemoveBookFromAllUserShelves(ctx context.Context, userID, bookID int64) error {
	if userID <= 0 || bookID <= 0 {
		return nil
	}

	taggerID := userID
	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		qtx := s.withTxQueries(tx)

		rows, err := qtx.ListBookTaggingsByTagger(ctx, gen.ListBookTaggingsByTaggerParams{
			TaggerID:   &taggerID,
			TaggableID: bookID,
		})
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}

		seenUserTags := make(map[int64]int64, len(rows))
		seenTags := make(map[int64]struct{}, len(rows))

		for _, r := range rows {
			if err := qtx.DeleteTaggingByID(ctx, r.ID); err != nil {
				return err
			}
			if r.UserTagID != nil {
				seenUserTags[*r.UserTagID] = r.TagID
			} else {
				seenTags[r.TagID] = struct{}{}
			}
		}

		for utID, tagID := range seenUserTags {
			coverURL, err := s.resolveLatestShelfCover(ctx, qtx, utID)
			if err != nil {
				return err
			}
			if _, _, err := s.syncShelfStatsAndSearch(ctx, tx, qtx, tagID, utID, coverURL, false); err != nil {
				return err
			}
			delete(seenTags, tagID)
		}

		for tagID := range seenTags {
			if _, err := qtx.SyncTagTaggingsCount(ctx, tagID); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return apperr.Internal("Không thể gỡ sách khỏi các kệ sách", err)
	}
	return nil
}

func (s *Service) resolveLatestShelfCover(ctx context.Context, qtx gen.Querier, userTagID int64) (string, error) {
	latestBookID, err := qtx.GetLatestBookIDByUserTag(ctx, &userTagID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	latestBooks, err := s.bookReader.GetByIDs(ctx, []int64{latestBookID})
	if err != nil {
		return "", err
	}
	if lb, ok := latestBooks[latestBookID]; ok {
		return lb.CoverImageURL, nil
	}
	return "", nil
}

func (s *Service) syncShelfStatsAndSearch(
	ctx context.Context,
	tx pgx.Tx,
	qtx gen.Querier,
	tagID int64,
	userTagID int64,
	coverURL string,
	touchLastUsed bool,
) (gen.Tag, gen.UserTag, error) {
	syncedUT, err := qtx.SyncUserTagStats(ctx, gen.SyncUserTagStatsParams{
		UserTagID:     &userTagID,
		CoverImageUrl: coverURL,
		TouchLastUsed: touchLastUsed,
	})
	if err != nil {
		return gen.Tag{}, gen.UserTag{}, err
	}

	syncedTag, err := qtx.SyncTagTaggingsCount(ctx, tagID)
	if err != nil {
		return gen.Tag{}, gen.UserTag{}, err
	}

	if err := s.syncSearchDocument(ctx, tx, syncedTag, syncedUT); err != nil {
		return gen.Tag{}, gen.UserTag{}, err
	}
	return syncedTag, syncedUT, nil
}
