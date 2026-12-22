package contracts

import "context"

type BookSummary struct {
	ID            int64
	Slug          string
	ProductKey    string
	Name          string
	Author        string
	CoverImageURL string
	RatingAverage float64
	RatingCount   int32
	OwnersCount   int32
}

type BookReader interface {
	GetBySlugOrID(ctx context.Context, slugOrID string) (BookSummary, error)
	GetByProductKey(ctx context.Context, productKey string) (BookSummary, error)
	GetByIDs(ctx context.Context, ids []int64) (map[int64]BookSummary, error)
}
