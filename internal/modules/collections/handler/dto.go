package handler

import (
	"time"

	"ob_v2/api/internal/modules/collections/service"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
)

type CreateCollectionRequest struct {
	Name        string `json:"name" binding:"required,min=2,max=100"`
	Description string `json:"description"`
	TagType     string `json:"tag_type" binding:"omitempty,oneof=collection shelf vote"`
	Visibility  string `json:"visibility" binding:"omitempty,oneof=public private"`
	BookID      *int64 `json:"book_id" binding:"omitempty,gt=0"`
}

type UpdateCollectionRequest struct {
	Visibility  *string `json:"visibility" binding:"omitempty,oneof=public private"`
	Description *string `json:"description"`
	BannerURL   *string `json:"banner_url"`
}

type ToggleBookRequest struct {
	TaggableType string `json:"taggable_type" binding:"omitempty,oneof=book"`
	TaggableID   int64  `json:"taggable_id" binding:"required,gt=0"`
	TagType      string `json:"tag_type" binding:"omitempty,oneof=collection shelf vote"`
}

type CollectionOwnerDTO struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Slug string `json:"slug"`
}

type CollectionDTO struct {
	ID             int64               `json:"id"`
	TagID          int64               `json:"tag_id"`
	Name           string              `json:"name"`
	Slug           string              `json:"slug"`
	Description    string              `json:"description"`
	BannerURL      string              `json:"banner_url"`
	CoverImageURL  string              `json:"cover_image_url"`
	CollectionType string              `json:"collection_type"`
	Visibility     string              `json:"visibility"`
	IsDefault      bool                `json:"is_default"`
	BooksCount     int32               `json:"books_count"`
	OwnerID        int64               `json:"owner_id"`
	CreatedAt      time.Time           `json:"created_at"`
	Owner          *CollectionOwnerDTO `json:"owner"`
}

type MyShelfDTO struct {
	TagID         int64  `json:"tag_id"`
	UserTagID     *int64 `json:"user_tag_id"`
	Name          string `json:"name"`
	Slug          string `json:"slug"`
	TagType       string `json:"tag_type"`
	IsDefault     bool   `json:"is_default"`
	Visibility    string `json:"visibility"`
	BooksCount    int32  `json:"books_count"`
	CoverImageURL string `json:"cover_image_url"`
	HasBook       bool   `json:"has_book"`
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
	Added         bool   `json:"added"`
	BooksCount    int32  `json:"books_count"`
	CoverImageURL string `json:"cover_image_url"`
	UserTagID     int64  `json:"user_tag_id"`
}

func toCollectionDTO(c service.CollectionWithOwner, photoHost string) CollectionDTO {
	var createdAt time.Time
	if c.UserTag.CreatedAt.Valid {
		createdAt = c.UserTag.CreatedAt.Time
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
		ID:             c.UserTag.ID,
		TagID:          c.Tag.ID,
		Name:           c.Tag.Name,
		Slug:           c.Tag.Slug,
		Description:    c.UserTag.Description,
		BannerURL:      mediakit.ResolveURL(photoHost, c.UserTag.BannerUrl),
		CoverImageURL:  mediakit.ResolveURL(photoHost, c.UserTag.CoverImageUrl),
		CollectionType: c.Tag.TagType,
		Visibility:     c.UserTag.Visibility,
		IsDefault:      c.Tag.IsDefault,
		BooksCount:     c.UserTag.BooksCount,
		OwnerID:        c.UserTag.UserID,
		CreatedAt:      createdAt,
		Owner:          owner,
	}
}

func toCollectionDTOs(items []service.CollectionWithOwner, photoHost string) []CollectionDTO {
	out := make([]CollectionDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toCollectionDTO(it, photoHost))
	}
	return out
}

func toMyShelfDTOs(items []service.MyShelfItem, photoHost string) []MyShelfDTO {
	out := make([]MyShelfDTO, 0, len(items))
	for _, it := range items {
		out = append(out, MyShelfDTO{
			TagID:         it.TagID,
			UserTagID:     it.UserTagID,
			Name:          it.Name,
			Slug:          it.Slug,
			TagType:       it.TagType,
			IsDefault:     it.IsDefault,
			Visibility:    it.Visibility,
			BooksCount:    it.BooksCount,
			CoverImageURL: mediakit.ResolveURL(photoHost, it.CoverImageURL),
			HasBook:       it.HasBook,
		})
	}
	return out
}
