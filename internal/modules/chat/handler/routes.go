package handler

import (
	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/platform/middleware"
)

func RegisterRoutes(v1 *gin.RouterGroup, h *ChatHandler, sse *SSEHandler, verifier contracts.TokenVerifier) {
	v1.GET("/chat/events", sse.Stream)

	chat := v1.Group("/chat")
	chat.Use(middleware.RequireAuth(verifier))

	chat.POST("/events/ticket", sse.CreateTicket)
	chat.GET("/users", h.SearchUsers)
	chat.GET("/conversations", h.ListConversations)
	chat.POST("/conversations/direct", h.CreateDirect)
	chat.GET("/conversations/:id/messages", h.ListMessages)
	chat.POST("/conversations/:id/messages", h.SendMessage)
	chat.DELETE("/conversations/:id/messages/:messageId", h.DeleteMessage)
	chat.PUT("/conversations/:id/messages/:messageId/reaction", h.ReactMessage)
	chat.POST("/conversations/:id/read", h.MarkRead)
	chat.POST("/conversations/:id/typing", h.Typing)
	chat.POST("/conversations/:id/clear", h.ClearHistory)
	chat.POST("/conversations/:id/mute", h.SetMuted)
}
