package handler

import (
	"context"
	"log/slog"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/modules/uploads/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type UploadService interface {
	SignS3(ctx context.Context, input service.SignS3Input) (service.SignS3Result, error)
	TrackUploadedURL(ctx context.Context, input service.TrackUploadedURLInput) (service.TrackUploadedURLResult, error)
}

type UploadHandler struct {
	svc UploadService
	log *slog.Logger
}

func NewUploadHandler(svc UploadService, log *slog.Logger) *UploadHandler {
	return &UploadHandler{svc: svc, log: log}
}

type SignS3Request struct {
	Folder      string `json:"folder" binding:"required"`
	FileName    string `json:"file_name" binding:"required"`
	ContentType string `json:"content_type" binding:"required"`
	FileSize    int64  `json:"file_size" binding:"required"`
}

func (h *UploadHandler) SignS3(c *gin.Context) {
	var req SignS3Request
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu ký URL tải ảnh không hợp lệ", err))
		return
	}

	res, err := h.svc.SignS3(c.Request.Context(), service.SignS3Input{
		Folder:      req.Folder,
		FileName:    req.FileName,
		ContentType: req.ContentType,
		FileSize:    req.FileSize,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, res, "OK")
}

type TrackUploadedURLRequest struct {
	S3Key       string `json:"s3_key" binding:"required"`
	S3URL       string `json:"s3_url" binding:"required"`
	FileName    string `json:"file_name"`
	FileSize    int64  `json:"file_size"`
	ContentType string `json:"content_type"`
	Width       int32  `json:"width"`
	Height      int32  `json:"height"`
}

func (h *UploadHandler) TrackUploadedURL(c *gin.Context) {
	var req TrackUploadedURLRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.Validation("Dữ liệu theo dõi ảnh không hợp lệ", err))
		return
	}

	res, err := h.svc.TrackUploadedURL(c.Request.Context(), service.TrackUploadedURLInput{
		S3Key:       req.S3Key,
		S3URL:       req.S3URL,
		FileName:    req.FileName,
		FileSize:    req.FileSize,
		ContentType: req.ContentType,
		Width:       req.Width,
		Height:      req.Height,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	httpkit.OK(c, res, "OK")
}
