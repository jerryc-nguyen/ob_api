package handler

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/realtime"
)

const sseHeartbeatInterval = 25 * time.Second

type SSEHandler struct {
	hub *realtime.Hub
	log *slog.Logger
}

func NewSSEHandler(hub *realtime.Hub, log *slog.Logger) *SSEHandler {
	return &SSEHandler{hub: hub, log: log}
}

func (h *SSEHandler) Stream(c *gin.Context) {
	actor, _ := contracts.ActorFromContext(c.Request.Context())

	rc := http.NewResponseController(c.Writer)
	_ = rc.SetWriteDeadline(time.Time{})

	_, ch, unsub := h.hub.Subscribe(actor.UserID)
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
