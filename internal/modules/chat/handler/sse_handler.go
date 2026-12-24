package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/service"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/httpkit"
)

const sseHeartbeatInterval = 25 * time.Second

type SSETicketService interface {
	CreateSSETicket(ctx context.Context, userID int64) (service.SSETicketView, error)
	ConsumeSSETicket(ctx context.Context, ticket string) (int64, error)
}

type SSEHandler struct {
	hub      *realtime.Hub
	svc      SSETicketService
	verifier contracts.TokenVerifier
	log      *slog.Logger
}

func NewSSEHandler(hub *realtime.Hub, svc SSETicketService, verifier contracts.TokenVerifier, log *slog.Logger) *SSEHandler {
	return &SSEHandler{hub: hub, svc: svc, verifier: verifier, log: log}
}

func (h *SSEHandler) SetVerifier(verifier contracts.TokenVerifier) {
	h.verifier = verifier
}

func (h *SSEHandler) CreateTicket(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())
	res, err := h.svc.CreateSSETicket(c.Request.Context(), actor.UserID)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}
	httpkit.OK(c, res, "ok")
}

func (h *SSEHandler) resolveUserID(c *gin.Context) (int64, error) {
	if ticket := strings.TrimSpace(c.Query("ticket")); ticket != "" {
		if h.svc == nil {
			return 0, apperr.Unauthorized("SSE ticket không được hỗ trợ", nil)
		}
		return h.svc.ConsumeSSETicket(c.Request.Context(), ticket)
	}

	var token string
	authHeader := c.GetHeader("Authorization")
	if strings.HasPrefix(authHeader, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	} else {
		token = strings.TrimSpace(c.GetHeader("X-Api-Token"))
	}
	if token == "" || h.verifier == nil {
		return 0, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", nil)
	}
	actor, err := h.verifier.Verify(token)
	if err != nil || actor.UserID <= 0 {
		return 0, apperr.Unauthorized("Bạn cần đăng nhập để tiếp tục", err)
	}
	return actor.UserID, nil
}

func (h *SSEHandler) Stream(c *gin.Context) {
	userID, err := h.resolveUserID(c)
	if err != nil {
		httpkit.Error(c, h.log, err)
		return
	}

	rc := http.NewResponseController(c.Writer)
	_ = rc.SetWriteDeadline(time.Time{})

	_, ch, unsub := h.hub.Subscribe(userID)
	defer unsub()

	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache, no-transform")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.WriteHeader(http.StatusOK)

	if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: {\"server_time\":%q}\n\n", realtime.EventReady, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return
	}
	c.Writer.Flush()

	ticker := time.NewTicker(sseHeartbeatInterval)
	defer ticker.Stop()

	ctxDone := c.Request.Context().Done()
	shutdownCh := h.hub.ShutdownCh()

	for {
		select {
		case <-ctxDone:
			return
		case <-shutdownCh:
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			if ev.ID != "" {
				if _, err := fmt.Fprintf(c.Writer, "id: %s\n", ev.ID); err != nil {
					return
				}
			}
			if _, err := fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", ev.Type, string(ev.Data)); err != nil {
				return
			}
			c.Writer.Flush()
		case <-ticker.C:
			if _, err := fmt.Fprint(c.Writer, ": ping\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
