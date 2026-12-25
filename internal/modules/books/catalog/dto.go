package catalog

import (
	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/presenter"
)

type ListBooksQuery struct {
	Filter string `form:"filter" binding:"omitempty,oneof=trending popular recent"`
}

type CollectionSummaryDTO struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	OwnerSlug  string `json:"owner_slug"`
	BooksCount int32  `json:"books_count"`
}

type BookDetailDTO struct {
	presenter.BookDTO
	ReviewsCount int64                  `json:"reviews_count"`
	Collections  []CollectionSummaryDTO `json:"collections"`
	Photos       []contracts.PhotoDTO   `json:"photos"`
}
