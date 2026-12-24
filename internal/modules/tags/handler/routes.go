package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *CollectionHandler, verifier contracts.TokenVerifier) {
	tagGroup := v1.Group("/tags")
	{
		tagGroup.GET("", middleware.OptionalAuth(verifier), h.List)
		tagGroup.GET("/me", middleware.RequireAuth(verifier), h.MyShelves)
		tagGroup.GET("/:slug", middleware.OptionalAuth(verifier), h.Detail)

		authed := tagGroup.Group("", middleware.RequireAuth(verifier))
		{
			authed.POST("", h.Create)
			authed.PATCH("/:slug", h.Update)
			authed.POST("/:slug/toggle", h.ToggleBook)
		}
	}
}
