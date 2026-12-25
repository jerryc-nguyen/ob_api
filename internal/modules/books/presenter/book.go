package presenter

import (
	"time"

	"ob_v2/api/internal/modules/books/store/gen"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/sanitizer"
)

type BookItem struct {
	ID                    int64
	BookID                int64
	Slug                  string
	ProductKey            string
	SourceKey             string
	Name                  string
	Author                string
	Isbn13                *int64
	Description           string
	CoverImageURL         string
	ImageURLs             []string
	Publisher             string
	Company               string
	Translator            string
	PageCount             *int32
	Size                  string
	CoverType             string
	PublishedAt           *time.Time
	UserUploadedImageURLs []string
	RatingAverage         float64
	RatingCount           int32
	OwnerID               int64
	OwnersCount           int32
	CreatedAt             time.Time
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

func BookItemFromCatalog(b gen.Book) BookItem {
	var publishedAt *time.Time
	if b.PublishedAt.Valid {
		t := b.PublishedAt.Time
		publishedAt = &t
	}
	return BookItem{
		ID:            b.ID,
		BookID:        b.ID,
		Slug:          b.Slug,
		ProductKey:    b.ProductKey,
		SourceKey:     b.SourceKey,
		Name:          b.Name,
		Author:        b.Author,
		Isbn13:        b.Isbn13,
		Description:   b.Description,
		CoverImageURL: b.CoverImageUrl,
		ImageURLs:     b.ImageUrls,
		Publisher:     b.Publisher,
		Company:       b.Company,
		Translator:    b.Translator,
		PageCount:     b.PageCount,
		Size:          b.Size,
		CoverType:     b.CoverType,
		PublishedAt:   publishedAt,
		RatingAverage: b.RatingAverage,
		RatingCount:   b.RatingCount,
		OwnersCount:   b.OwnersCount,
		CreatedAt:     b.CreatedAt.Time,
	}
}

func ToBookDTO(item BookItem, san *sanitizer.Sanitizer, photoHost string) BookDTO {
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

func ToBookDTOs(items []BookItem, san *sanitizer.Sanitizer, photoHost string) []BookDTO {
	out := make([]BookDTO, 0, len(items))
	for _, it := range items {
		out = append(out, ToBookDTO(it, san, photoHost))
	}
	return out
}

func CoalesceStr(override *string, fallback string) string {
	if override != nil && *override != "" {
		return *override
	}
	return fallback
}
