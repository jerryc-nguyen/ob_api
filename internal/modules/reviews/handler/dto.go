package handler

import (
	"encoding/json"
	"time"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/service"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/sanitizer"
)

type FeedsQuery struct {
	Sort     string `form:"sort" binding:"omitempty,oneof=latest most_favorited"`
	UserSlug string `form:"user_slug"`
}

type CreateReviewRequest struct {
	BookSlug    string          `json:"book_slug"`
	ProductKey  string          `json:"product_key"`
	BookID      *int64          `json:"book_id"`
	Title       string          `json:"title"`
	Content     string          `json:"content"`
	ContentHTML string          `json:"content_html"`
	ContentJSON json.RawMessage `json:"content_json"`
	VoteStar    int32           `json:"vote_star" binding:"required,min=1,max=5"`
}

type UpdateReviewRequest struct {
	Title       *string         `json:"title"`
	Content     *string         `json:"content"`
	ContentHTML *string         `json:"content_html"`
	ContentJSON json.RawMessage `json:"content_json"`
	VoteStar    *int32          `json:"vote_star" binding:"omitempty,min=1,max=5"`
}

type UpsertDraftRequest struct {
	ReviewID    *int64          `json:"review_id"`
	Title       string          `json:"title"`
	Content     string          `json:"content"`
	ContentHTML string          `json:"content_html"`
	ContentJSON json.RawMessage `json:"content_json"`
	VoteStar    int32           `json:"vote_star" binding:"omitempty,min=0,max=5"`
}

type ToggleVoteRequest struct {
	VotableType string `json:"votable_type" binding:"required"`
	VotableID   int64  `json:"votable_id" binding:"required,gt=0"`
}

type ReviewUserDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	AvatarURL string `json:"avatar_url"`
}

type ReviewBookDTO struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Author        string `json:"author"`
	Slug          string `json:"slug"`
	ProductKey    string `json:"product_key"`
	CoverImageURL string `json:"cover_image_url"`
}

type CommentDTO struct {
	ID              int64          `json:"id"`
	Comment         string         `json:"comment"`
	CommentableType string         `json:"commentable_type"`
	CommentableID   int64          `json:"commentable_id"`
	ParentID        *int64         `json:"parent_id"`
	CachedVotesUp   int32          `json:"cached_votes_up"`
	CreatedAt       time.Time      `json:"created_at"`
	User            *ReviewUserDTO `json:"user"`
}

type ReviewDTO struct {
	ID              int64          `json:"id"`
	Title           string         `json:"title"`
	Content         string         `json:"content"`
	VoteStar        int32          `json:"vote_star"`
	ProductKey      string         `json:"product_key"`
	ProductID       int64          `json:"product_id"`
	CommentsCount   int32          `json:"comments_count"`
	CachedVotesUp   int32          `json:"cached_votes_up"`
	ConfirmedOrigin bool                 `json:"confirmed_origin"`
	PublishedAt     *time.Time           `json:"published_at,omitempty"`
	ContentJSON     json.RawMessage      `json:"content_json,omitempty"`
	CreatedAt       time.Time            `json:"created_at"`
	UpdatedAt       time.Time            `json:"updated_at"`
	SafeContentHTML string               `json:"safe_content_html"`
	CoverImageURL   string               `json:"cover_image_url"`
	Photos          []contracts.PhotoDTO `json:"photos"`
	User            *ReviewUserDTO       `json:"user"`
	Book            *ReviewBookDTO `json:"book"`
	Comments        []CommentDTO   `json:"comments"`
}

type ArticleDraftDTO struct {
	ID              int64           `json:"id"`
	Kind            string          `json:"kind"`
	BookID          *int64          `json:"book_id"`
	ReviewID        *int64          `json:"review_id"`
	Title           string          `json:"title"`
	Content         string          `json:"content"`
	SafeContentHTML string          `json:"safe_content_html"`
	ContentJSON     json.RawMessage `json:"content_json,omitempty"`
	VoteStar        int32           `json:"vote_star"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type MyBookReviewDTO struct {
	Review *ReviewDTO       `json:"review"`
	Draft  *ArticleDraftDTO `json:"draft"`
}

type ToggleVoteDTO struct {
	Voted      bool  `json:"voted"`
	VotesCount int32 `json:"votes_count"`
}

func toCommentDTO(c service.CommentHydrated, photoHost string) CommentDTO {
	var user *ReviewUserDTO
	if c.User != nil {
		user = &ReviewUserDTO{
			ID:        c.User.ID,
			Name:      c.User.Name,
			Slug:      c.User.Slug,
			AvatarURL: mediakit.ResolveURL(photoHost, c.User.AvatarURL),
		}
	}
	return CommentDTO{
		ID:              c.Comment.ID,
		Comment:         c.Comment.Comment,
		CommentableType: c.Comment.CommentableType,
		CommentableID:   c.Comment.CommentableID,
		ParentID:        c.Comment.ParentID,
		CachedVotesUp:   c.Comment.CachedVotesUp,
		CreatedAt:       c.Comment.CreatedAt.Time,
		User:            user,
	}
}

func toReviewDTO(r service.ReviewHydrated, san *sanitizer.Sanitizer, photoHost string, rawPhotos []contracts.Photo) ReviewDTO {
	rawHTML := r.Review.ContentHtml
	if rawHTML == "" {
		rawHTML = r.Review.Content
	}
	safeHTML := rawHTML
	if san != nil {
		safeHTML = san.CleanUGC(rawHTML)
	}

	var user *ReviewUserDTO
	if r.User != nil {
		user = &ReviewUserDTO{
			ID:        r.User.ID,
			Name:      r.User.Name,
			Slug:      r.User.Slug,
			AvatarURL: mediakit.ResolveURL(photoHost, r.User.AvatarURL),
		}
	}

	var book *ReviewBookDTO
	if r.Book != nil {
		book = &ReviewBookDTO{
			ID:            r.Book.ID,
			Name:          r.Book.Name,
			Author:        r.Book.Author,
			Slug:          r.Book.Slug,
			ProductKey:    r.Book.ProductKey,
			CoverImageURL: mediakit.ResolveURL(photoHost, r.Book.CoverImageURL),
		}
	}

	comments := make([]CommentDTO, 0, len(r.Comments))
	for _, c := range r.Comments {
		comments = append(comments, toCommentDTO(c, photoHost))
	}

	coverURL, gallery := mediakit.SplitReviewPhotos(photoHost, rawPhotos)

	var publishedAt *time.Time
	if r.Review.PublishedAt.Valid {
		t := r.Review.PublishedAt.Time
		publishedAt = &t
	}
	var contentJSON json.RawMessage
	if len(r.Review.ContentJson) > 0 {
		contentJSON = json.RawMessage(r.Review.ContentJson)
	}

	return ReviewDTO{
		ID:              r.Review.ID,
		Title:           r.Review.Title,
		Content:         r.Review.Content,
		VoteStar:        r.Review.VoteStar,
		ProductKey:      r.Review.ProductKey,
		ProductID:       r.Review.BookID,
		CommentsCount:   r.Review.CommentsCount,
		CachedVotesUp:   r.Review.CachedVotesUp,
		ConfirmedOrigin: r.Review.ConfirmedOrigin,
		PublishedAt:     publishedAt,
		ContentJSON:     contentJSON,
		CreatedAt:       r.Review.CreatedAt.Time,
		UpdatedAt:       r.Review.UpdatedAt.Time,
		SafeContentHTML: safeHTML,
		CoverImageURL:   coverURL,
		Photos:          gallery,
		User:            user,
		Book:            book,
		Comments:        comments,
	}
}

func toArticleDraftDTO(d gen.ArticleDraft, san *sanitizer.Sanitizer) ArticleDraftDTO {
	rawHTML := d.ContentHtml
	if rawHTML == "" {
		rawHTML = d.Content
	}
	safeHTML := rawHTML
	if san != nil {
		safeHTML = san.CleanUGC(rawHTML)
	}
	var contentJSON json.RawMessage
	if len(d.ContentJson) > 0 {
		contentJSON = json.RawMessage(d.ContentJson)
	}
	return ArticleDraftDTO{
		ID:              d.ID,
		Kind:            d.Kind,
		BookID:          d.BookID,
		ReviewID:        d.ReviewID,
		Title:           d.Title,
		Content:         d.Content,
		SafeContentHTML: safeHTML,
		ContentJSON:     contentJSON,
		VoteStar:        d.VoteStar,
		CreatedAt:       d.CreatedAt.Time,
		UpdatedAt:       d.UpdatedAt.Time,
	}
}
