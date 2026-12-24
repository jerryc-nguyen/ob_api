package collections

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/collections/store/gen"
)

type PublicCollectionReader struct {
	queries    gen.Querier
	userReader contracts.UserReader
}

func NewPublicCollectionReader(queries gen.Querier, userReader contracts.UserReader) *PublicCollectionReader {
	return &PublicCollectionReader{queries: queries, userReader: userReader}
}

func (r *PublicCollectionReader) ListByBookID(ctx context.Context, bookID int64, limit int32) ([]contracts.CollectionSummary, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := r.queries.ListPublicUserTagsByBookID(ctx, gen.ListPublicUserTagsByBookIDParams{
		TaggableID: bookID,
		Limit:      limit,
	})
	if err != nil {
		return nil, err
	}

	var ownersMap map[int64]contracts.UserSummary
	if r.userReader != nil && len(rows) > 0 {
		ownerIDs := make([]int64, 0, len(rows))
		seen := make(map[int64]struct{}, len(rows))
		for _, row := range rows {
			if _, ok := seen[row.UserID]; !ok {
				seen[row.UserID] = struct{}{}
				ownerIDs = append(ownerIDs, row.UserID)
			}
		}
		if m, uErr := r.userReader.GetByIDs(ctx, ownerIDs); uErr == nil {
			ownersMap = m
		}
	}

	out := make([]contracts.CollectionSummary, 0, len(rows))
	for _, c := range rows {
		var ownerSlug string
		if u, ok := ownersMap[c.UserID]; ok {
			ownerSlug = u.Slug
		}
		out = append(out, contracts.CollectionSummary{
			ID:         c.ID,
			Name:       c.Name,
			Slug:       c.Slug,
			OwnerSlug:  ownerSlug,
			BooksCount: c.BooksCount,
		})
	}
	return out, nil
}

func (r *PublicCollectionReader) ExistsCollectionBook(ctx context.Context, id int64) (bool, error) {
	_, err := r.queries.GetTaggingByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}
