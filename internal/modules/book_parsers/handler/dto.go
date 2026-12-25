package handler

import (
	"time"

	"ob_v2/api/internal/modules/book_parsers/tiki"
	"ob_v2/api/internal/platform/sanitizer"
)

type ParseBookRequest struct {
	URL string `json:"url" binding:"required"`
}

type ParsedBookDTO struct {
	SourceKey     string     `json:"source_key"`
	Name          string     `json:"name"`
	Author        string     `json:"author"`
	Isbn13        *int64     `json:"isbn13"`
	Description   string     `json:"description"`
	CoverImageURL string     `json:"cover_image_url"`
	ImageURLs     []string   `json:"image_urls"`
	Publisher     string     `json:"publisher"`
	Company       string     `json:"company"`
	Translator    string     `json:"translator"`
	PageCount     *int32     `json:"page_count"`
	Size          string     `json:"size"`
	CoverType     string     `json:"cover_type"`
	PublishedAt   *time.Time `json:"published_at"`
}

func toParsedBookDTO(b tiki.ParsedBook, san *sanitizer.Sanitizer) ParsedBookDTO {
	desc := b.Description
	if san != nil {
		desc = san.CleanUGC(desc)
	}
	imgs := b.ImageURLs
	if imgs == nil {
		imgs = []string{}
	}
	return ParsedBookDTO{
		SourceKey:     b.SourceKey,
		Name:          b.Name,
		Author:        b.Author,
		Isbn13:        b.Isbn13,
		Description:   desc,
		CoverImageURL: b.CoverImageURL,
		ImageURLs:     imgs,
		Publisher:     b.Publisher,
		Company:       b.Company,
		Translator:    b.Translator,
		PageCount:     b.PageCount,
		Size:          b.Size,
		CoverType:     b.CoverType,
		PublishedAt:   b.PublishedAt,
	}
}
