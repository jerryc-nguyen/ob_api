package service

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type CollectionBookItem struct {
	ProductCollectionID int64
	VotesCount          int32
	Book                contracts.BookSummary
}

type CollectionDetailResult struct {
	Collection CollectionWithOwner
	Items      []CollectionBookItem
	Meta       httpkit.PaginationMeta
}

func (s *Service) CollectionDetail(ctx context.Context, slug, userSlug string, p httpkit.Pagination) (CollectionDetailResult, error) {
	if strings.TrimSpace(userSlug) == "" {
		return s.collectionDetailByTagSlug(ctx, slug, p)
	}

	col, err := s.findUserTag(ctx, slug, userSlug)
	if err != nil {
		return CollectionDetailResult{}, err
	}

	utID := col.UserTag.ID
	total, err := s.queries.CountTaggingsByUserTag(ctx, &utID)
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải sách trong bộ sưu tập", err)
	}

	taggings, err := s.queries.ListTaggingsByUserTag(ctx, gen.ListTaggingsByUserTagParams{
		UserTagID: &utID,
		Limit:     int32(p.PerPage),
		Offset:    int32(p.Offset()),
	})
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải sách trong bộ sưu tập", err)
	}

	bookIDs := make([]int64, 0, len(taggings))
	for _, tg := range taggings {
		if tg.TaggableType == "book" {
			bookIDs = append(bookIDs, tg.TaggableID)
		}
	}

	booksMap, err := s.bookReader.GetByIDs(ctx, bookIDs)
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải thông tin sách", err)
	}

	items := make([]CollectionBookItem, 0, len(taggings))
	for _, tg := range taggings {
		b, ok := booksMap[tg.TaggableID]
		if !ok {
			continue
		}
		items = append(items, CollectionBookItem{
			ProductCollectionID: tg.ID,
			VotesCount:          tg.SortValue1,
			Book:                b,
		})
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return CollectionDetailResult{
		Collection: col,
		Items:      items,
		Meta: httpkit.PaginationMeta{
			CurrentPage: p.Page,
			TotalPages:  totalPages,
			TotalCount:  total,
		},
	}, nil
}

func (s *Service) collectionDetailByTagSlug(ctx context.Context, slug string, p httpkit.Pagination) (CollectionDetailResult, error) {
	tag, err := s.queries.GetTagBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CollectionDetailResult{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		return CollectionDetailResult{}, apperr.Internal("Không thể tải bộ sưu tập", err)
	}

	total, err := s.queries.CountDistinctBooksByTagSlug(ctx, slug)
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải sách trong bộ sưu tập", err)
	}

	rows, err := s.queries.ListDistinctBooksByTagSlug(ctx, gen.ListDistinctBooksByTagSlugParams{
		Slug:   slug,
		Limit:  int32(p.PerPage),
		Offset: int32(p.Offset()),
	})
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải sách trong bộ sưu tập", err)
	}

	bookIDs := make([]int64, 0, len(rows))
	for _, r := range rows {
		bookIDs = append(bookIDs, r.TaggableID)
	}

	booksMap, err := s.bookReader.GetByIDs(ctx, bookIDs)
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải thông tin sách", err)
	}

	items := make([]CollectionBookItem, 0, len(rows))
	for _, r := range rows {
		b, ok := booksMap[r.TaggableID]
		if !ok {
			continue
		}
		items = append(items, CollectionBookItem{
			ProductCollectionID: r.ID,
			VotesCount:          r.SortValue1,
			Book:                b,
		})
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return CollectionDetailResult{
		Collection: CollectionWithOwner{
			Tag: tag,
			UserTag: gen.UserTag{
				ID:         tag.ID,
				TagID:      tag.ID,
				Visibility: "public",
				BooksCount: int32(total),
				CreatedAt:  tag.CreatedAt,
				UpdatedAt:  tag.UpdatedAt,
			},
		},
		Items: items,
		Meta: httpkit.PaginationMeta{
			CurrentPage: p.Page,
			TotalPages:  totalPages,
			TotalCount:  total,
		},
	}, nil
}

func (s *Service) findUserTag(ctx context.Context, slug, userSlug string) (CollectionWithOwner, error) {
	actor, hasActor := contracts.ActorFromContext(ctx)

	if uSlug := strings.TrimSpace(userSlug); uSlug != "" {
		owner, err := s.userReader.GetBySlug(ctx, uSlug)
		if err != nil {
			return CollectionWithOwner{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		row, err := s.queries.GetUserTagByUserAndSlug(ctx, gen.GetUserTagByUserAndSlugParams{
			UserID: owner.ID,
			Slug:   slug,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return CollectionWithOwner{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
			}
			return CollectionWithOwner{}, apperr.Internal("Không thể tải bộ sưu tập", err)
		}
		if row.Visibility == "private" && (!hasActor || actor.UserID != row.UserID) {
			return CollectionWithOwner{}, apperr.NotFound("Không tìm thấy bộ sưu tập", nil)
		}
		ownerCopy := owner
		return rowToCollectionWithOwner(row.TagID, row.Name, row.Slug, row.TagType, row.IsDefault,
			row.ID, row.UserID, row.Visibility, row.Description, row.BannerUrl, row.CoverImageUrl,
			row.BooksCount, row.LastUsedAt, row.CreatedAt, row.UpdatedAt, &ownerCopy), nil
	}

	if hasActor {
		if row, err := s.queries.GetUserTagByUserAndSlug(ctx, gen.GetUserTagByUserAndSlugParams{
			UserID: actor.UserID,
			Slug:   slug,
		}); err == nil {
			var ownerPtr *contracts.UserSummary
			if u, uErr := s.userReader.GetByID(ctx, row.UserID); uErr == nil {
				ownerPtr = &u
			}
			return rowToCollectionWithOwner(row.TagID, row.Name, row.Slug, row.TagType, row.IsDefault,
				row.ID, row.UserID, row.Visibility, row.Description, row.BannerUrl, row.CoverImageUrl,
				row.BooksCount, row.LastUsedAt, row.CreatedAt, row.UpdatedAt, ownerPtr), nil
		}
	}

	row, err := s.queries.GetPublicUserTagBySlug(ctx, slug)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CollectionWithOwner{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		return CollectionWithOwner{}, apperr.Internal("Không thể tải bộ sưu tập", err)
	}
	var ownerPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, row.UserID); uErr == nil {
		ownerPtr = &u
	}
	return rowToCollectionWithOwner(row.TagID, row.Name, row.Slug, row.TagType, row.IsDefault,
		row.ID, row.UserID, row.Visibility, row.Description, row.BannerUrl, row.CoverImageUrl,
		row.BooksCount, row.LastUsedAt, row.CreatedAt, row.UpdatedAt, ownerPtr), nil
}

func rowToCollectionWithOwner(
	tagID int64, name, slug, tagType string, isDefault bool,
	utID, userID int64, visibility, description, bannerURL, coverImageURL string,
	booksCount int32, lastUsedAt, createdAt, updatedAt pgtype.Timestamptz,
	owner *contracts.UserSummary,
) CollectionWithOwner {
	return CollectionWithOwner{
		Tag: gen.Tag{
			ID:        tagID,
			Name:      name,
			Slug:      slug,
			TagType:   tagType,
			IsDefault: isDefault,
		},
		UserTag: gen.UserTag{
			ID:            utID,
			UserID:        userID,
			TagID:         tagID,
			Visibility:    visibility,
			Description:   description,
			BannerUrl:     bannerURL,
			CoverImageUrl: coverImageURL,
			BooksCount:    booksCount,
			LastUsedAt:    lastUsedAt,
			CreatedAt:     createdAt,
			UpdatedAt:     updatedAt,
		},
		Owner: owner,
	}
}
