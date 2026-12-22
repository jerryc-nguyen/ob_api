package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"ob_v2/api/internal/modules/chat/store/gen"
)

type PGListener struct {
	pool *pgxpool.Pool
	hub  *Hub
	log  *slog.Logger
}

func NewPGListener(pool *pgxpool.Pool, hub *Hub, log *slog.Logger) *PGListener {
	return &PGListener{pool: pool, hub: hub, log: log}
}

func (l *PGListener) Start(ctx context.Context) {
	if l.pool == nil || l.hub == nil {
		return
	}
	backoff := time.Second
	const maxBackoff = 15 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}
		err := l.listenOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil && l.log != nil {
			l.log.Warn("pg chat_events listener disconnected", "error", err, "retry_in", backoff)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (l *PGListener) listenOnce(ctx context.Context) error {
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN "+ChannelChatEvents); err != nil {
		return err
	}

	for {
		notification, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}
		var env NotifyEnvelope
		if err := json.Unmarshal([]byte(notification.Payload), &env); err != nil {
			if l.log != nil {
				l.log.Warn("invalid chat_events payload", "error", err)
			}
			continue
		}
		l.hub.PublishLocal(env.RecipientUserIDs, env.Event)
	}
}

func (l *PGListener) Notify(ctx context.Context, db gen.DBTX, recipientIDs []int64, ev Event, fallback Event) error {
	if len(recipientIDs) == 0 {
		return nil
	}
	payload, err := EncodeNotifyPayload(recipientIDs, ev, fallback)
	if err != nil {
		return err
	}
	if db == nil {
		if l.hub != nil {
			l.hub.PublishLocal(recipientIDs, ev)
		}
		return nil
	}
	_, err = db.Exec(ctx, "SELECT pg_notify($1, $2)", ChannelChatEvents, payload)
	return err
}
