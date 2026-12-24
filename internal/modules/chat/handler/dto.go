package handler

type CreateDirectRequest struct {
	TargetUserID int64 `json:"target_user_id" binding:"required"`
}

type SendMessageRequest struct {
	ClientMsgID      string `json:"client_msg_id"`
	Body             string `json:"body" binding:"required"`
	ReplyToMessageID *int64 `json:"reply_to_message_id"`
}

type MarkReadRequest struct {
	LastReadMessageID int64 `json:"last_read_message_id"`
}

type TypingRequest struct {
	IsTyping bool `json:"is_typing"`
}

type MuteRequest struct {
	Muted bool `json:"muted"`
}

type ReactMessageRequest struct {
	Emoji string `json:"emoji"`
}
