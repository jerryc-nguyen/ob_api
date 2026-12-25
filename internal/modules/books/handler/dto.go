package handler

import (
	"time"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/service"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/sanitizer"
)

type ListBooksQuery struct {
	Filter string `form:"filter" binding:"omitempty,oneof=trending popular recent"`
}

type AddMyBookRequest struct {
	ProductKey            string     `json:"product_key"`
	SourceKey             string     `json:"source_key"`
	Name                  string     `json:"name"`
	Author                string     `json:"author"`
	Description           string     `json:"description"`
	Isbn13                *int64     `json:"isbn13"`
	CoverImageURL         string     `json:"cover_image_url"`
	ImageURLs             []string   `json:"image_urls"`
	Publisher             string     `json:"publisher"`
	Company               string     `json:"company"`
	Translator            string     `json:"translator"`
	PageCount             *int32     `json:"page_count"`
	Size                  string     `json:"size"`
	CoverType             string     `json:"cover_type"`
	PublishedAt           *time.Time `json:"published_at"`
	UserUploadedImageURLs []string   `json:"user_uploaded_image_urls"`
}

type UpdateMyBookRequest struct {
	Name        *string `json:"name"`
	Author      *string `json:"author"`
	Description *string `json:"description"`
}

type BookDTO struct {
	ID                    int64      `json:"id"`
	Slug                  string     `json:"slug"`
	ProductKey            string     `json:"product_key"`
	SourceKey             string     `json:"source_key"`
	Name                  string     `json:"name"`
	Author                string     `json:"author"`
	Isbn13                *int64     `json:"isbn13"`
	Description           string     `json:"description"`
	CoverImageURL         string     `json:"cover_image_url"`
	ImageURLs             []string   `json:"image_urls"`
	Publisher             string     `json:"publisher"`
	Company               string     `json:"company"`
	Translator            string     `json:"translator"`
	PageCount             *int32     `json:"page_count"`
	Size                  string     `json:"size"`
	CoverType             string     `json:"cover_type"`
	PublishedAt           *time.Time `json:"published_at"`
	UserUploadedImageURLs []string   `json:"user_uploaded_image_urls"`
	RatingAverage         float64    `json:"rating_average"`
	RatingCount           int32      `json:"rating_count"`
	OwnerID               int64      `json:"owner_id"`
	ProductDetailID       int64      `json:"product_detail_id"`
	CreatedAt             time.Time  `json:"created_at"`
	OwnersCount           int32      `json:"owners_count"`
	ObookRatingAverage    float64    `json:"obook_rating_average"`
	ObookRatingCount      int32      `json:"obook_rating_count"`
}

type CollectionSummaryDTO struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	OwnerSlug  string `json:"owner_slug"`
	BooksCount int32  `json:"books_count"`
}

type BookDetailDTO struct {
	BookDTO
	ReviewsCount int64                  `json:"reviews_count"`
	Collections  []CollectionSummaryDTO `json:"collections"`
	Photos       []contracts.PhotoDTO   `json:"photos"`
}

type UserProfileDTO struct {
	ID                  int64     `json:"id"`
	Slug                string    `json:"slug"`
	Email               string    `json:"email"`
	Name                string    `json:"name"`
	AvatarURL           string    `json:"avatar_url"`
	About               string    `json:"about"`
	City                string    `json:"city"`
	Role                string    `json:"role"`
	AvailableBooksCount int32     `json:"available_books_count"`
	CreatedAt           time.Time `json:"created_at"`
}

type UserBooksDTO struct {
	User  UserProfileDTO         `json:"user"`
	Items []BookDTO              `json:"items"`
	Meta  httpkit.PaginationMeta `json:"meta"`
}

func toBookDTO(item service.BookItem, san *sanitizer.Sanitizer, photoHost string) BookDTO {
	desc := item.Description
	if san != nil {
		desc = san.CleanUGC(desc)
	}
	imageURLs := item.ImageURLs
	if imageURLs == nil {
		imageURLs = []string{}
	}
	userUploadedURLs := make([]string, 0, len(item.UserUploadedImageURLs))
	for _, u := range item.UserUploadedImageURLs {
		userUploadedURLs = append(userUploadedURLs, mediakit.ResolveURL(photoHost, u))
	}
	return BookDTO{
		ID:                    item.ID,
		Slug:                  item.Slug,
		ProductKey:            item.ProductKey,
		SourceKey:             item.SourceKey,
		Name:                  item.Name,
		Author:                item.Author,
		Isbn13:                item.Isbn13,
		Description:           desc,
		CoverImageURL:         mediakit.ResolveURL(photoHost, item.CoverImageURL),
		ImageURLs:             imageURLs,
		Publisher:             item.Publisher,
		Company:               item.Company,
		Translator:            item.Translator,
		PageCount:             item.PageCount,
		Size:                  item.Size,
		CoverType:             item.CoverType,
		PublishedAt:           item.PublishedAt,
		UserUploadedImageURLs: userUploadedURLs,
		RatingAverage:         item.RatingAverage,
		RatingCount:           item.RatingCount,
		OwnerID:               item.OwnerID,
		ProductDetailID:       item.BookID,
		CreatedAt:             item.CreatedAt,
		OwnersCount:           item.OwnersCount,
		ObookRatingAverage:    item.RatingAverage,
		ObookRatingCount:      item.RatingCount,
	}
}

func toBookDTOs(items []service.BookItem, san *sanitizer.Sanitizer, photoHost string) []BookDTO {
	out := make([]BookDTO, 0, len(items))
	for _, it := range items {
		out = append(out, toBookDTO(it, san, photoHost))
	}
	return out
}

func toUserProfileDTO(u contracts.UserSummary, photoHost string) UserProfileDTO {
	return UserProfileDTO{
		ID:                  u.ID,
		Slug:                u.Slug,
		Email:               u.Email,
		Name:                u.Name,
		AvatarURL:           mediakit.ResolveURL(photoHost, u.AvatarURL),
		About:               u.About,
		City:                u.City,
		Role:                u.Role,
		AvailableBooksCount: u.AvailableBooksCount,
		CreatedAt:           u.CreatedAt,
	}
}
