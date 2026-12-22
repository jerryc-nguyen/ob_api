package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/db"
	"ob_v2/api/internal/platform/sanitizer"
)

type Publisher interface {
	Publish(ctx context.Context, db gen.DBTX, recipients []int64, ev realtime.Event, fallback realtime.Event) error
}

type Service struct {
	queries    gen.Querier
	withTx     func(pgx.Tx) gen.Querier
	txMgr      db.TxManager
	userReader contracts.UserReader
	sanitizer  *sanitizer.Sanitizer
	publisher  Publisher
}

func New(
	queries gen.Querier,
	withTx func(pgx.Tx) gen.Querier,
	txMgr db.TxManager,
	userReader contracts.UserReader,
	san *sanitizer.Sanitizer,
	publisher Publisher,
) *Service {
	return &Service{
		queries:    queries,
		withTx:     withTx,
		txMgr:      txMgr,
		userReader: userReader,
		sanitizer:  san,
		publisher:  publisher,
	}
}

type UserBrief struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Slug      string `json:"slug"`
	AvatarURL string `json:"avatar_url"`
}

type ReplyPreview struct {
	ID         int64  `json:"id"`
	SenderName string `json:"sender_name"`
	Body       string `json:"body"`
	Deleted    bool   `json:"deleted"`
}

type MessageView struct {
	ID             int64          `json:"id"`
	ConversationID int64          `json:"conversation_id"`
	SenderID       *int64         `json:"sender_id"`
	Sender         *UserBrief     `json:"sender"`
	Kind           string         `json:"kind"`
	Body           string         `json:"body"`
	ReplyTo        *ReplyPreview  `json:"reply_to"`
	Meta           map[string]any `json:"meta"`
	ClientMsgID    *string        `json:"client_msg_id"`
	Deleted        bool           `json:"deleted"`
	CreatedAt      time.Time      `json:"created_at"`
}

type ConversationView struct {
	ID                    int64      `json:"id"`
	Kind                  string     `json:"kind"`
	Title                 string     `json:"title"`
	AvatarURL             string     `json:"avatar_url"`
	Peer                  *UserBrief `json:"peer"`
	LastMessageID         *int64     `json:"last_message_id"`
	LastMessagePreview    string     `json:"last_message_preview"`
	LastMessageAt         *time.Time `json:"last_message_at"`
	UnreadCount           int64      `json:"unread_count"`
	Muted                 bool       `json:"muted"`
	PeerLastReadMessageID int64      `json:"peer_last_read_message_id"`
	MembersCount          int32      `json:"members_count"`
}

func (s *Service) requireActiveMember(ctx context.Context, q gen.Querier, conversationID, userID int64) (gen.ConversationMember, error) {
	member, err := q.GetConversationMember(ctx, conversationID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return gen.ConversationMember{}, apperr.Forbidden("Bạn không phải thành viên của cuộc trò chuyện này", err)
		}
		return gen.ConversationMember{}, err
	}
	if member.Status != "active" {
		return gen.ConversationMember{}, apperr.Forbidden("Bạn không còn trong cuộc trò chuyện này", nil)
	}
	return member, nil
}

func (s *Service) publishEvent(ctx context.Context, db gen.DBTX, recipients []int64, evType string, payload any, fallbackPayload any) {
	if s.publisher == nil || len(recipients) == 0 {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	ev := realtime.Event{
		ID:   fmt.Sprintf("%d", time.Now().UnixNano()),
		Type: evType,
		Data: raw,
	}
	fallback := ev
	if fallbackPayload != nil {
		if fbRaw, fbErr := json.Marshal(fallbackPayload); fbErr == nil {
			fallback = realtime.Event{ID: ev.ID, Type: evType, Data: fbRaw}
		}
	}
	_ = s.publisher.Publish(ctx, db, recipients, ev, fallback)
}

func toUserBrief(u contracts.UserSummary) UserBrief {
	return UserBrief{
		ID:        u.ID,
		Name:      u.Name,
		Slug:      u.Slug,
		AvatarURL: u.AvatarURL,
	}
}

func directKey(a, b int64) string {
	if a > b {
		a, b = b, a
	}
	return fmt.Sprintf("%d:%d", a, b)
}
