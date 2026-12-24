package realtime

import (
	"encoding/json"
	"fmt"
)

const (
	EventReady            = "ready"
	EventMessageCreated         = "message.created"
	EventMessageDeleted         = "message.deleted"
	EventMessageReactionUpdated = "message.reaction.updated"
	EventConversationRead       = "conversation.read"
	EventTyping           = "typing"

	ChannelChatEvents     = "chat_events"
	maxNotifyPayloadBytes = 7000
)

type Event struct {
	ID   string          `json:"id"`
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

type NotifyEnvelope struct {
	RecipientUserIDs []int64 `json:"recipient_user_ids"`
	Event            Event   `json:"event"`
}

func EncodeNotifyPayload(recipientIDs []int64, ev Event, fallback Event) (string, error) {
	env := NotifyEnvelope{
		RecipientUserIDs: recipientIDs,
		Event:            ev,
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	if len(raw) <= maxNotifyPayloadBytes {
		return string(raw), nil
	}

	env.Event = fallback
	rawFallback, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	if len(rawFallback) > maxNotifyPayloadBytes {
		return "", fmt.Errorf("fallback notify payload exceeds %d bytes", maxNotifyPayloadBytes)
	}
	return string(rawFallback), nil
}
