package handler

import "github.com/gin-gonic/gin"

func RegisterRoutes(v1 *gin.RouterGroup, h *SearchHandler) {
	searchGroup := v1.Group("/search")
	{
		searchGroup.GET("/books", h.Books)
		searchGroup.GET("/autocomplete", h.Autocomplete)
	}
}
