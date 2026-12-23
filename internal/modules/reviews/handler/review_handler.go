package handler

import (
	"context"
	"log/slog"
	"strconv"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/reviews/service"
	"ob_v2/api/internal/modules/reviews/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
	"ob_v2/api/internal/platform/sanitizer"
)

type ReviewService interface {
	Feeds(ctx context.Context, input service.FeedsInput) ([]service.ReviewHydrated, httpkit.PaginationMeta, error)
	GetReview(ctx context.Context, reviewID int64) (service.ReviewHydrated, error)
	GetMyBookReview(ctx context.Context, bookSlug string) (service.MyBookReviewResult, error)
	CreateReview(ctx context.Context, input service.CreateReviewInput) (service.ReviewHydrated, error)
	UpdateReview(ctx context.Context, reviewID int64, input service.UpdateReviewInput) (service.ReviewHydrated, error)
	DeleteReview(ctx context.Context, reviewID int64) error
	UpsertReviewDraft(ctx context.Context, bookSlug string, input service.UpsertDraftInput) (gen.ArticleDraft, error)
	DeleteDraft(ctx context.Context, draftID int64) error
	ToggleVote(ctx context.Context, votableType string, votableID int64) (service.ToggleVoteResult, error)
}

type ReviewHandler struct {
	svc         ReviewService
	photoReader contracts.PhotoReader
	photoHost   string
	san         *sanitizer.Sanitizer
	log         *slog.Logger
}

func NewReviewHandler(svc ReviewService, san *sanitizer.Sanitizer, log *slog.Logger) *ReviewHandler {
	return &ReviewHandler{svc: svc, san: san, log: log}
}

func (h *ReviewHandler) SetPhotoReader(pr contracts.PhotoReader) {
	h.photoReader = pr
}

func (h *ReviewHandler) SetPhotoHost(host string) {
	h.photoHost = host
}

func (h *ReviewHandler) toReviewDTOsWithPhotos(ctx context.Context, items []service.ReviewHydrated) []ReviewDTO {
	var photosByID map[int64][]contracts.Photo
	if h.photoReader != nil && len(items) > 0 {
		ids := make([]int64, len(items))
		for i, it := range items {
			ids[i] = it.Review.ID
		}
		if loaded, err := h.photoReader.ListByAttachableIDs(ctx, "review", ids); err == nil {
			photosByID = loaded
		}
	}
	dtos := make([]ReviewDTO, 0, len(items))
	for _, it := range items {
		dtos = append(dtos, toReviewDTO(it, h.san, h.photoHost, photosByID[it.Review.ID]))
	}
	return dtos
}

func (h *ReviewHandler) toReviewDTOWithPhotos(ctx context.Context, item service.ReviewHydrated) ReviewDTO {
	var rawPhotos []contracts.Photo
	if h.photoReader != nil {
		if loaded, err := h.photoReader.ListByAttachable(ctx, "review", item.Review.ID); err == nil {
			rawPhotos = loaded
		}
	}
	return toReviewDTO(item, h.san, h.photoHost, rawPhotos)
}

func (h *ReviewHandler) Feeds(c *gin.Context) {
	var q FeedsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Tham số sắp xếp không hợp lệ", err))
		return
	}

	p := httpkit.ParsePagination(c)
	items, meta, err := h.svc.Feeds(c.Request.Context(), service.FeedsInput{
		Sort:       q.Sort,
		UserSlug:   q.UserSlug,
		Pagination: p,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, httpkit.PaginatedData[ReviewDTO]{Items: h.toReviewDTOsWithPhotos(c.Request.Context(), items), Meta: meta}, "OK")
}

func (h *ReviewHandler) BookReviews(c *gin.Context) {
	var q FeedsQuery
	if err := c.ShouldBindQuery(&q); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Tham số sắp xếp không hợp lệ", err))
		return
	}

	p := httpkit.ParsePagination(c)
	items, meta, err := h.svc.Feeds(c.Request.Context(), service.FeedsInput{
		Sort:       q.Sort,
		BookSlug:   c.Param("slug"),
		Pagination: p,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, httpkit.PaginatedData[ReviewDTO]{Items: h.toReviewDTOsWithPhotos(c.Request.Context(), items), Meta: meta}, "OK")
}

func (h *ReviewHandler) GetReview(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID review không hợp lệ", err))
		return
	}

	res, err := h.svc.GetReview(c.Request.Context(), id)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, h.toReviewDTOWithPhotos(c.Request.Context(), res), "OK")
}

func (h *ReviewHandler) MyReview(c *gin.Context) {
	res, err := h.svc.GetMyBookReview(c.Request.Context(), c.Param("slug"))
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	var revDTO *ReviewDTO
	if res.Review != nil {
		dto := h.toReviewDTOWithPhotos(c.Request.Context(), *res.Review)
		revDTO = &dto
	}
	var draftDTO *ArticleDraftDTO
	if res.Draft != nil {
		dto := toArticleDraftDTO(*res.Draft, h.san)
		draftDTO = &dto
	}

	httpkit.OK(c, MyBookReviewDTO{Review: revDTO, Draft: draftDTO}, "OK")
}

func (h *ReviewHandler) UpsertDraft(c *gin.Context) {
	var req UpsertDraftRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu bản nháp không hợp lệ", err))
		return
	}

	draft, err := h.svc.UpsertReviewDraft(c.Request.Context(), c.Param("slug"), service.UpsertDraftInput{
		ReviewID:    req.ReviewID,
		Title:       req.Title,
		Content:     req.Content,
		ContentHTML: req.ContentHTML,
		ContentJSON: req.ContentJSON,
		VoteStar:    req.VoteStar,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, toArticleDraftDTO(draft, h.san), "Đã lưu bản nháp")
}

func (h *ReviewHandler) DeleteDraft(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID bản nháp không hợp lệ", err))
		return
	}

	if err := h.svc.DeleteDraft(c.Request.Context(), id); err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK[any](c, nil, "Đã xóa bản nháp")
}

func (h *ReviewHandler) CreateReview(c *gin.Context) {
	var req CreateReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu review không hợp lệ", err))
		return
	}

	res, err := h.svc.CreateReview(c.Request.Context(), service.CreateReviewInput{
		BookSlug:    req.BookSlug,
		ProductKey:  req.ProductKey,
		BookID:      req.BookID,
		Title:       req.Title,
		Content:     req.Content,
		ContentHTML: req.ContentHTML,
		ContentJSON: req.ContentJSON,
		VoteStar:    req.VoteStar,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.Created(c, h.toReviewDTOWithPhotos(c.Request.Context(), res), "Đã đăng review")
}

func (h *ReviewHandler) UpdateReview(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID review không hợp lệ", err))
		return
	}

	var req UpdateReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu cập nhật không hợp lệ", err))
		return
	}

	res, err := h.svc.UpdateReview(c.Request.Context(), id, service.UpdateReviewInput{
		Title:       req.Title,
		Content:     req.Content,
		ContentHTML: req.ContentHTML,
		ContentJSON: req.ContentJSON,
		VoteStar:    req.VoteStar,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, h.toReviewDTOWithPhotos(c.Request.Context(), res), "Đã cập nhật review")
}

func (h *ReviewHandler) DeleteReview(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		httpkit.Error(c, h.log, apperr.BadRequest("ID review không hợp lệ", err))
		return
	}

	if err := h.svc.DeleteReview(c.Request.Context(), id); err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK[any](c, nil, "Đã xóa review")
}

func (h *ReviewHandler) ToggleVote(c *gin.Context) {
	var req ToggleVoteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu vote không hợp lệ", err))
		return
	}

	res, err := h.svc.ToggleVote(c.Request.Context(), req.VotableType, req.VotableID)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, ToggleVoteDTO{
		Voted:      res.Voted,
		VotesCount: res.VotesCount,
	}, "OK")
}
