package handler

import (
	"time"

	"ob_v2/api/internal/modules/comments/service"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
)

type ListCommentsQuery struct {
	CommentableType string `form:"commentable_type" binding:"required"`
	CommentableID   int64  `form:"commentable_id" binding:"required,gt=0"`
	Sort            string `form:"sort" binding:"omitempty,oneof=newest oldest top"`
}

type CreateCommentRequest struct {
	CommentableType string `json:"commentable_type" binding:"required"`
	CommentableID   int64  `json:"commentable_id" binding:"required,gt=0"`
	Comment         string `json:"comment" binding:"required"`
	ParentID        *int64 `json:"parent_id"`
}

type UpdateCommentRequest struct {
	Comment string `json:"comment" binding:"required"`
}

type CommentUserDTO struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	AvatarURL string `json:"avatar_url"`
}

type SearchMentionsQuery struct {
	Query           string `form:"q"`
	CommentableType string `form:"commentable_type"`
	CommentableID   int64  `form:"commentable_id"`
	Limit           int32  `form:"limit"`
}

type MentionCandidatesResponse struct {
	Items []CommentUserDTO `json:"items"`
}

type CommentDTO struct {
	ID              int64            `json:"id"`
	Comment         string           `json:"comment"`
	CommentableType string           `json:"commentable_type"`
	CommentableID   int64            `json:"commentable_id"`
	ParentID        *int64           `json:"parent_id"`
	CachedVotesUp   int32            `json:"cached_votes_up"`
	VotedByMe       bool             `json:"voted_by_me"`
	IsEdited        bool             `json:"is_edited"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
	User            *CommentUserDTO  `json:"user"`
	Mentions        []CommentUserDTO `json:"mentions"`
}

type CommentThreadDTO struct {
	CommentDTO
	Replies      []CommentDTO `json:"replies"`
	RepliesCount int          `json:"replies_count"`
}

type CommentListResponse struct {
	Items         []CommentThreadDTO     `json:"items"`
	Meta          httpkit.PaginationMeta `json:"meta"`
	TotalComments int64                  `json:"total_comments"`
}

func toCommentDTO(c service.CommentHydrated, photoHost string) CommentDTO {
	var user *CommentUserDTO
	if c.User != nil {
		user = &CommentUserDTO{
			ID:        c.User.ID,
			Name:      c.User.Name,
			Slug:      c.User.Slug,
			AvatarURL: mediakit.ResolveURL(photoHost, c.User.AvatarURL),
		}
	}
	mentions := make([]CommentUserDTO, 0, len(c.Mentions))
	for _, m := range c.Mentions {
		mentions = append(mentions, CommentUserDTO{
			ID:        m.ID,
			Name:      m.Name,
			Slug:      m.Slug,
			AvatarURL: mediakit.ResolveURL(photoHost, m.AvatarURL),
		})
	}
	return CommentDTO{
		ID:              c.Comment.ID,
		Comment:         c.Comment.Comment,
		CommentableType: c.Comment.CommentableType,
		CommentableID:   c.Comment.CommentableID,
		ParentID:        c.Comment.ParentID,
		CachedVotesUp:   c.Comment.CachedVotesUp,
		VotedByMe:       c.VotedByMe,
		IsEdited:        c.IsEdited,
		CreatedAt:       c.Comment.CreatedAt.Time,
		UpdatedAt:       c.Comment.UpdatedAt.Time,
		User:            user,
		Mentions:        mentions,
	}
}

func toCommentThreadDTO(t service.CommentThreadHydrated, photoHost string) CommentThreadDTO {
	replies := make([]CommentDTO, 0, len(t.Replies))
	for _, r := range t.Replies {
		replies = append(replies, toCommentDTO(r, photoHost))
	}
	return CommentThreadDTO{
		CommentDTO:   toCommentDTO(t.CommentHydrated, photoHost),
		Replies:      replies,
		RepliesCount: len(replies),
	}
}
