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

type SearchUserDTO struct {
	ID                  int64  `json:"id"`
	Name                string `json:"name"`
	Slug                string `json:"slug"`
	AvatarURL           string `json:"avatar_url"`
	City                string `json:"city"`
	AvailableBooksCount int32  `json:"available_books_count"`
}

type AutocompleteDTO struct {
	Books []SearchBookDTO `json:"books"`
	Users []SearchUserDTO `json:"users"`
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

func toSearchUserDTOs(users []contracts.UserSummary, photoHost string) []SearchUserDTO {
	out := make([]SearchUserDTO, 0, len(users))
	for _, u := range users {
		out = append(out, SearchUserDTO{
			ID:                  u.ID,
			Name:                u.Name,
			Slug:                u.Slug,
			AvatarURL:           mediakit.ResolveURL(photoHost, u.AvatarURL),
			City:                u.City,
			AvailableBooksCount: u.AvailableBooksCount,
		})
	}
	return out
}
