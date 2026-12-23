package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *UploadHandler, verifier contracts.TokenVerifier) {
	uploadsGroup := v1.Group("/uploads", middleware.RequireAuth(verifier))
	{
		uploadsGroup.POST("/sign-s3", h.SignS3)
		uploadsGroup.POST("/track-uploaded-url", h.TrackUploadedURL)
	}
}
