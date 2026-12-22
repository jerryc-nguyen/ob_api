package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *CommentHandler, verifier contracts.TokenVerifier) {
	v1.GET("/comments", middleware.OptionalAuth(verifier), h.ListComments)
	v1.GET("/comments/mentions", middleware.OptionalAuth(verifier), h.SearchMentions)

	authed := v1.Group("", middleware.RequireAuth(verifier))
	{
		authed.POST("/comments", h.CreateComment)
		authed.PATCH("/comments/:id", h.UpdateComment)
		authed.DELETE("/comments/:id", h.DeleteComment)
	}
}
