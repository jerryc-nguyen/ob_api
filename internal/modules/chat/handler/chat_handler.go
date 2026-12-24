package handler

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

type ChatService interface {
	SearchUsers(ctx context.Context, actorID int64, query string, limit int32) ([]service.UserBrief, error)
	ListConversations(ctx context.Context, actorID int64, input service.ListConversationsInput) (service.ListConversationsResult, error)
	GetOrCreateDirect(ctx context.Context, actorID, targetUserID int64) (service.ConversationView, error)
	ListMessages(ctx context.Context, actorID, conversationID int64, input service.ListMessagesInput) (service.ListMessagesResult, error)
	SendMessage(ctx context.Context, actorID, conversationID int64, input service.SendMessageInput) (service.SendMessageResult, error)
	DeleteMessage(ctx context.Context, actorID, conversationID, messageID int64) (service.MessageView, error)
	ReactMessage(ctx context.Context, actorID, conversationID, messageID int64, emoji string) (service.ReactMessageResult, error)
	MarkRead(ctx context.Context, actorID, conversationID, lastReadMessageID int64) (service.MarkReadResult, error)
	SetTyping(ctx context.Context, actorID, conversationID int64, isTyping bool) error
	ClearHistory(ctx context.Context, actorID, conversationID int64) (int64, error)
	SetMuted(ctx context.Context, actorID, conversationID int64, muted bool) (*time.Time, error)
}

type ChatHandler struct {
	svc ChatService
	log *slog.Logger
}

func NewChatHandler(svc ChatService, log *slog.Logger) *ChatHandler {
	return &ChatHandler{svc: svc, log: log}
}

func parseIDParam(c *gin.Context, name string) (int64, error) {
	v, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || v <= 0 {
		return 0, apperr.BadRequest("ID không hợp lệ", err)
	}
	return v, nil
}

func parseQueryInt64(c *gin.Context, key string) int64 {
	raw := c.Query(key)
	if raw == "" {
		return 0
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func (h *ChatHandler) SearchUsers(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	items, err := h.svc.SearchUsers(c.Request.Context(), actor.UserID, c.Query("q"), int32(parseQueryInt64(c, "limit")))
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, gin.H{"items": items}, "ok")
}

func (h *ChatHandler) ListConversations(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	var beforeAt *time.Time
	if rawAt := c.Query("before_at"); rawAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, rawAt); err == nil {
			beforeAt = &parsed
		}
	}
	res, err := h.svc.ListConversations(c.Request.Context(), actor.UserID, service.ListConversationsInput{
		Query:      c.Query("q"),
		UnreadOnly: c.Query("unread_only") == "true",
		BeforeAt:   beforeAt,
		BeforeID:   parseQueryInt64(c, "before_id"),
		Limit:      int32(parseQueryInt64(c, "limit")),
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, res, "ok")
}

func (h *ChatHandler) CreateDirect(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	var req CreateDirectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.BadRequest("Dữ liệu không hợp lệ", err))
		return
	}
	conv, err := h.svc.GetOrCreateDirect(c.Request.Context(), actor.UserID, req.TargetUserID)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, gin.H{"conversation": conv}, "ok")
}

func (h *ChatHandler) ListMessages(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	res, err := h.svc.ListMessages(c.Request.Context(), actor.UserID, convID, service.ListMessagesInput{
		BeforeID: parseQueryInt64(c, "before_id"),
		AfterID:  parseQueryInt64(c, "after_id"),
		Limit:    int32(parseQueryInt64(c, "limit")),
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, res, "ok")
}

func (h *ChatHandler) SendMessage(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	var req SendMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.BadRequest("Dữ liệu tin nhắn không hợp lệ", err))
		return
	}
	res, err := h.svc.SendMessage(c.Request.Context(), actor.UserID, convID, service.SendMessageInput{
		ClientMsgID:      req.ClientMsgID,
		Body:             req.Body,
		ReplyToMessageID: req.ReplyToMessageID,
	})
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	if res.Created {
		httpkit.Created(c, gin.H{"message": res.Message}, "created")
		return
	}
	httpkit.OK(c, gin.H{"message": res.Message}, "ok")
}

func (h *ChatHandler) DeleteMessage(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	msgID, err := parseIDParam(c, "messageId")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	msg, err := h.svc.DeleteMessage(c.Request.Context(), actor.UserID, convID, msgID)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, gin.H{"message": msg}, "deleted")
}

func (h *ChatHandler) MarkRead(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	var req MarkReadRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.BadRequest("Dữ liệu không hợp lệ", err))
		return
	}
	res, err := h.svc.MarkRead(c.Request.Context(), actor.UserID, convID, req.LastReadMessageID)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, res, "ok")
}

func (h *ChatHandler) Typing(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	var req TypingRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.BadRequest("Dữ liệu không hợp lệ", err))
		return
	}
	if err := h.svc.SetTyping(c.Request.Context(), actor.UserID, convID, req.IsTyping); err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, gin.H{"ok": true}, "ok")
}

func (h *ChatHandler) ClearHistory(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	clearedBefore, err := h.svc.ClearHistory(c.Request.Context(), actor.UserID, convID)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, gin.H{"conversation_id": convID, "cleared_before_message_id": clearedBefore}, "ok")
}

func (h *ChatHandler) SetMuted(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	var req MuteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.BadRequest("Dữ liệu không hợp lệ", err))
		return
	}
	mutedUntil, err := h.svc.SetMuted(c.Request.Context(), actor.UserID, convID, req.Muted)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, gin.H{"conversation_id": convID, "muted_until": mutedUntil}, "ok")
}

func (h *ChatHandler) ReactMessage(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	convID, err := parseIDParam(c, "id")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	msgID, err := parseIDParam(c, "messageId")
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	var req ReactMessageRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpkit.Error(c, h.log, apperr.BadRequest("Dữ liệu không hợp lệ", err))
		return
	}
	res, err := h.svc.ReactMessage(c.Request.Context(), actor.UserID, convID, msgID, req.Emoji)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, res, "ok")
}
