package handler

import (
	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/mediakit"
)

type SearchBookDTO struct {
	ID                 int64   `json:"id"`
	Slug               string  `json:"slug"`
	ProductKey         string  `json:"product_key"`
	Name               string  `json:"name"`
	Author             string  `json:"author"`
	CoverImageURL      string  `json:"cover_image_url"`
	RatingAverage      float64 `json:"rating_average"`
	RatingCount        int32   `json:"rating_count"`
	OwnersCount        int32   `json:"owners_count"`
	ObookRatingAverage float64 `json:"obook_rating_average"`
	ObookRatingCount   int32   `json:"obook_rating_count"`
}

type SearchCollectionDTO struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	BooksCount int32  `json:"books_count"`
}

type AutocompleteDTO struct {
	Books       []SearchBookDTO       `json:"books"`
	Collections []SearchCollectionDTO `json:"collections"`
}

func toSearchBookDTOs(books []contracts.BookSummary, photoHost string) []SearchBookDTO {
	out := make([]SearchBookDTO, 0, len(books))
	for _, b := range books {
		out = append(out, SearchBookDTO{
			ID:                 b.ID,
			Slug:               b.Slug,
			ProductKey:         b.ProductKey,
			Name:               b.Name,
			Author:             b.Author,
			CoverImageURL:      mediakit.ResolveURL(photoHost, b.CoverImageURL),
			RatingAverage:      b.RatingAverage,
			RatingCount:        b.RatingCount,
			OwnersCount:        b.OwnersCount,
			ObookRatingAverage: b.RatingAverage,
			ObookRatingCount:   b.RatingCount,
		})
	}
	return out
}

func toSearchCollectionDTOs(cols []contracts.CollectionSummary) []SearchCollectionDTO {
	out := make([]SearchCollectionDTO, 0, len(cols))
	for _, c := range cols {
		out = append(out, SearchCollectionDTO{
			ID:         c.ID,
			Name:       c.Name,
			Slug:       c.Slug,
			BooksCount: c.BooksCount,
		})
	}
	return out
}
