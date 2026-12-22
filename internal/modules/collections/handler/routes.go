package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *CollectionHandler, verifier contracts.TokenVerifier) {
	colGroup := v1.Group("/collections")
	{
		colGroup.GET("", h.List)
		colGroup.GET("/:slug", h.Detail)

		authed := colGroup.Group("", middleware.RequireAuth(verifier))
		{
			authed.POST("", h.Create)
			authed.POST("/:slug/toggle_book", h.ToggleBook)
		}
	}
}
