package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, bh *BookHandler, mh *MyBookHandler, verifier contracts.TokenVerifier) {
	booksGroup := v1.Group("/books")
	{
		booksGroup.GET("", bh.List)
		booksGroup.GET("/:slug", bh.Detail)
	}

	v1.GET("/users/:slug/books", bh.UserBooks)

	myBooksGroup := v1.Group("/my_books", middleware.RequireAuth(verifier))
	{
		myBooksGroup.POST("", mh.Add)
		myBooksGroup.PATCH("/:id", mh.Update)
		myBooksGroup.DELETE("/:id", mh.Delete)
	}
}
