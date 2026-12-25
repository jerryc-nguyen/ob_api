package tags

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/tags/service"
	"ob_v2/api/internal/modules/tags/store/gen"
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

	out := make([]contracts.CollectionSummary, 0, len(rows))
	for _, c := range rows {
		out = append(out, contracts.CollectionSummary{
			ID:         c.ID,
			Name:       c.Name,
			Slug:       c.Slug,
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

type PublicShelfToggler struct {
	svc *service.Service
}

func NewPublicShelfToggler(svc *service.Service) *PublicShelfToggler {
	return &PublicShelfToggler{svc: svc}
}

func (t *PublicShelfToggler) ToggleBook(ctx context.Context, shelfSlug string, bookID int64) (contracts.ShelfToggleResult, error) {
	res, err := t.svc.ToggleBook(ctx, service.ToggleBookInput{
		Slug:         shelfSlug,
		TaggableType: "book",
		TaggableID:   bookID,
	})
	if err != nil {
		return contracts.ShelfToggleResult{}, err
	}
	return contracts.ShelfToggleResult{
		Saved:      res.Added,
		BooksCount: res.BooksCount,
	}, nil
}

type PublicShelfBookRemover struct {
	svc *service.Service
}

func NewPublicShelfBookRemover(svc *service.Service) *PublicShelfBookRemover {
	return &PublicShelfBookRemover{svc: svc}
}

func (r *PublicShelfBookRemover) RemoveBookFromAllUserShelves(ctx context.Context, userID, bookID int64) error {
	return r.svc.RemoveBookFromAllUserShelves(ctx, userID, bookID)
}
