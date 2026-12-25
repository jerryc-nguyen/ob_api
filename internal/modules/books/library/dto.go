package library

import (
	"time"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/books/presenter"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
)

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
	Items []presenter.BookDTO    `json:"items"`
	Meta  httpkit.PaginationMeta `json:"meta"`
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
