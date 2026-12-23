package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *ReviewHandler, verifier contracts.TokenVerifier) {
	v1.GET("/feeds", h.Feeds)
	v1.GET("/books/:slug/reviews", h.BookReviews)
	v1.GET("/reviews/:id", middleware.OptionalAuth(verifier), h.GetReview)

	authed := v1.Group("", middleware.RequireAuth(verifier))
	{
		authed.GET("/books/:slug/my-review", h.MyReview)
		authed.POST("/reviews", h.CreateReview)
		authed.PATCH("/reviews/:id", h.UpdateReview)
		authed.DELETE("/reviews/:id", h.DeleteReview)

		authed.POST("/votes/toggle", h.ToggleVote)
	}
}
