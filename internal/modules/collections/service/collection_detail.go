package service

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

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

func (s *Service) CollectionDetail(ctx context.Context, slugOrID, userSlug string, p httpkit.Pagination) (CollectionDetailResult, error) {
	col, err := s.findCollection(ctx, slugOrID, userSlug)
	if err != nil {
		return CollectionDetailResult{}, err
	}

	total, err := s.queries.CountCollectionBooks(ctx, col.ID)
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải sách trong bộ sưu tập", err)
	}

	cbs, err := s.queries.ListCollectionBooks(ctx, gen.ListCollectionBooksParams{
		CollectionID: col.ID,
		Limit:        int32(p.PerPage),
		Offset:       int32(p.Offset()),
	})
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải sách trong bộ sưu tập", err)
	}

	bookIDs := make([]int64, 0, len(cbs))
	for _, cb := range cbs {
		bookIDs = append(bookIDs, cb.BookID)
	}

	booksMap, err := s.bookReader.GetByIDs(ctx, bookIDs)
	if err != nil {
		return CollectionDetailResult{}, apperr.Internal("Không thể tải thông tin sách", err)
	}

	items := make([]CollectionBookItem, 0, len(cbs))
	for _, cb := range cbs {
		b, ok := booksMap[cb.BookID]
		if !ok {
			continue
		}
		items = append(items, CollectionBookItem{
			ProductCollectionID: cb.ID,
			VotesCount:          cb.VotesCount,
			Book:                b,
		})
	}

	var ownerPtr *contracts.UserSummary
	if u, uErr := s.userReader.GetByID(ctx, col.OwnerID); uErr == nil {
		ownerPtr = &u
	}

	totalPages := int(math.Ceil(float64(total) / float64(p.PerPage)))
	return CollectionDetailResult{
		Collection: CollectionWithOwner{Collection: col, Owner: ownerPtr},
		Items:      items,
		Meta: httpkit.PaginationMeta{
			CurrentPage: p.Page,
			TotalPages:  totalPages,
			TotalCount:  total,
		},
	}, nil
}

func (s *Service) findCollection(ctx context.Context, slugOrID, userSlug string) (gen.Collection, error) {
	if id, err := strconv.ParseInt(slugOrID, 10, 64); err == nil && id > 0 {
		col, err := s.queries.GetCollectionByID(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return gen.Collection{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
			}
			return gen.Collection{}, apperr.Internal("Không thể tải bộ sưu tập", err)
		}
		return col, nil
	}

	if uSlug := strings.TrimSpace(userSlug); uSlug != "" {
		owner, err := s.userReader.GetBySlug(ctx, uSlug)
		if err != nil {
			return gen.Collection{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		col, err := s.queries.GetCollectionBySlugAndOwner(ctx, gen.GetCollectionBySlugAndOwnerParams{
			Slug:    slugOrID,
			OwnerID: owner.ID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return gen.Collection{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
			}
			return gen.Collection{}, apperr.Internal("Không thể tải bộ sưu tập", err)
		}
		return col, nil
	}

	col, err := s.queries.GetCollectionBySlug(ctx, slugOrID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return gen.Collection{}, apperr.NotFound("Không tìm thấy bộ sưu tập", err)
		}
		return gen.Collection{}, apperr.Internal("Không thể tải bộ sưu tập", err)
	}
	return col, nil
}
