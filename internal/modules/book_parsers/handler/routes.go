package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *Handler, verifier contracts.TokenVerifier) {
	v1.POST("/books/parse", middleware.RequireAuth(verifier), h.Parse)
}
