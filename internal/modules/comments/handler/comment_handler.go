package handler

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/comments/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/mediakit"
)

type CommentService interface {
	ListComments(ctx context.Context, input service.ListCommentsInput) (service.ListCommentsResult, error)
	SearchMentions(ctx context.Context, input service.SearchMentionsInput) ([]contracts.UserSummary, error)
	CreateComment(ctx context.Context, input service.CreateCommentInput) (service.CommentHydrated, error)
	UpdateComment(ctx context.Context, commentID int64, body string) (service.CommentHydrated, error)
	DeleteComment(ctx context.Context, commentID int64) error
}

type CommentHandler struct {
	svc       CommentService
	log       *slog.Logger
	photoHost string
}

func NewCommentHandler(svc CommentService, log *slog.Logger) *CommentHandler {
	return &CommentHandler{svc: svc, log: log}
}

func (h *CommentHandler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *CommentHandler) ListComments(c *gin.Context) {
	var q ListCommentsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Tham số tải bình luận không hợp lệ", err))
		return
	}

	p := httpkit.ParsePagination(c)
	res, err := h.svc.ListComments(c.Request.Context(), service.ListCommentsInput{
		CommentableType: q.CommentableType,
		CommentableID:   q.CommentableID,
		Sort:            q.Sort,
		Pagination:      p,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	items := make([]CommentThreadDTO, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, toCommentThreadDTO(it, h.photoHost))
	}

	httpkit.OK(c, CommentListResponse{
		Items:         items,
		Meta:          res.Meta,
		TotalComments: res.TotalComments,
	}, "OK")
}

func (h *CommentHandler) SearchMentions(c *gin.Context) {
	var q SearchMentionsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Tham số tìm kiếm không hợp lệ", err))
		return
	}

	users, err := h.svc.SearchMentions(c.Request.Context(), service.SearchMentionsInput{
		Query:           q.Query,
		CommentableType: q.CommentableType,
		CommentableID:   q.CommentableID,
		Limit:           q.Limit,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	items := make([]CommentUserDTO, 0, len(users))
	for _, u := range users {
		items = append(items, CommentUserDTO{
			ID:        u.ID,
			Name:      u.Name,
			Slug:      u.Slug,
			AvatarURL: mediakit.ResolveURL(h.photoHost, u.AvatarURL),
		})
	}
	httpkit.OK(c, MentionCandidatesResponse{Items: items}, "OK")
}

func (h *CommentHandler) CreateComment(c *gin.Context) {
	var req CreateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu bình luận không hợp lệ", err))
		return
	}

	res, err := h.svc.CreateComment(c.Request.Context(), service.CreateCommentInput{
		CommentableType: req.CommentableType,
		CommentableID:   req.CommentableID,
		Comment:         req.Comment,
		ParentID:        req.ParentID,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.Created(c, toCommentDTO(res, h.photoHost), "Đã bình luận")
}

func (h *CommentHandler) UpdateComment(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID bình luận không hợp lệ", err))
		return
	}

	var req UpdateCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Nội dung bình luận không được để trống", err))
		return
	}

	res, err := h.svc.UpdateComment(c.Request.Context(), id, req.Comment)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toCommentDTO(res, h.photoHost), "Đã cập nhật bình luận")
}

func (h *CommentHandler) DeleteComment(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID bình luận không hợp lệ", err))
		return
	}

	if err := h.svc.DeleteComment(c.Request.Context(), id); err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK[any](c, nil, "Đã xóa bình luận")
}
