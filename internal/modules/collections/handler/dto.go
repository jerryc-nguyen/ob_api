package handler

import (
	"time"

	"ob_v2/api/internal/modules/collections/service"
	"ob_v2/api/internal/platform/httpkit"
)

type CreateCollectionRequest struct {
	Name           string `json:"name" binding:"required,min=2,max=100"`
	Description    string `json:"description"`
	CollectionType string `json:"collection_type" binding:"omitempty,oneof=collection shelf vote"`
}

type ToggleBookRequest struct {
	BookID int64 `json:"book_id" binding:"required,gt=0"`
}

type CollectionOwnerDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type CollectionDTO struct {
	ID             int64               `json:"id"`
	Name           string              `json:"name"`
	Slug           string              `json:"slug"`
	Description    string              `json:"description"`
	BannerURL      string              `json:"banner_url"`
	CollectionType string              `json:"collection_type"`
	IsDefault      bool                `json:"is_default"`
	BooksCount     int32               `json:"books_count"`
	OwnerID        int64               `json:"owner_id"`
	CreatedAt      time.Time           `json:"created_at"`
	Owner          *CollectionOwnerDTO `json:"owner"`
}

type CollectionBookDTO struct {
	ID                  int64   `json:"id"`
	Slug                string  `json:"slug"`
	ProductKey          string  `json:"product_key"`
	Name                string  `json:"name"`
	Author              string  `json:"author"`
	CoverImageURL       string  `json:"cover_image_url"`
	RatingAverage       float64 `json:"rating_average"`
	RatingCount         int32   `json:"rating_count"`
	OwnersCount         int32   `json:"owners_count"`
	ProductCollectionID int64   `json:"product_collection_id"`
	VotesCount          int32   `json:"votes_count"`
}

type CollectionDetailDTO struct {
	CollectionDTO
	Items []CollectionBookDTO    `json:"items"`
	Meta  httpkit.PaginationMeta `json:"meta"`
}

type ToggleBookResponseDTO struct {
	Added      bool  `json:"added"`
	BooksCount int32 `json:"books_count"`
}

func toCollectionDTO(c service.CollectionWithOwner) CollectionDTO {
	var createdAt time.Time
	if c.Collection.CreatedAt.Valid {
		createdAt = c.Collection.CreatedAt.Time
	}
	var owner *CollectionOwnerDTO
	if c.Owner != nil {
		owner = &CollectionOwnerDTO{
			ID:   c.Owner.ID,
			Name: c.Owner.Name,
			Slug: c.Owner.Slug,
		}
	}
	return CollectionDTO{
		ID:             c.Collection.ID,
		Name:           c.Collection.Name,
		Slug:           c.Collection.Slug,
		Description:    c.Collection.Description,
		BannerURL:      c.Collection.BannerUrl,
		CollectionType: c.Collection.CollectionType,
		IsDefault:      c.Collection.IsDefault,
		BooksCount:     c.Collection.BooksCount,
		OwnerID:        c.Collection.OwnerID,
		CreatedAt:      createdAt,
		Owner:          owner,
	}
}

func toCollectionDTOs(items []service.CollectionWithOwner) []CollectionDTO {
	out := make([]CollectionDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toCollectionDTO(it))
	}
	return out
}
