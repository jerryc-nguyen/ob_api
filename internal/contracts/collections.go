package contracts

import "context"

type CollectionSummary struct {
	ID         int64
	Name       string
	Slug       string
	OwnerSlug  string
	BooksCount int32
}

type CollectionReader interface {
	ListByBookID(ctx context.Context, bookID int64, limit int32) ([]CollectionSummary, error)
	ExistsCollectionBook(ctx context.Context, id int64) (bool, error)
}
