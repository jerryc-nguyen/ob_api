package service

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/store/gen"
	"ob_v2/api/internal/platform/apperr"
)

type ListMessagesInput struct {
	BeforeID int64
	AfterID  int64
	Limit    int32
}

type ListMessagesResult struct {
	Items                 []MessageView `json:"items"`
	HasMore               bool          `json:"has_more"`
	PeerLastReadMessageID int64         `json:"peer_last_read_message_id"`
}

type SendMessageInput struct {
	ClientMsgID      string
	Body             string
	ReplyToMessageID *int64
}

type SendMessageResult struct {
	Message MessageView `json:"message"`
	Created bool        `json:"-"`
}

type ReactMessageResult struct {
	MessageID int64           `json:"message_id"`
	Reactions []ReactionGroup `json:"reactions"`
}

func (s *Service) ListMessages(ctx context.Context, actorID, conversationID int64, input ListMessagesInput) (ListMessagesResult, error) {
	member, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID)
	if err != nil {
		return ListMessagesResult{}, err
	}

	limit := input.Limit
	if limit <= 0 || limit > 100 {
		limit = 30
	}

	var rows []gen.Message
	if input.AfterID > 0 {
		rows, err = s.queries.ListMessagesAfter(ctx, conversationID, member.ClearedBeforeMessageID, input.AfterID, limit+1)
	} else {
		rows, err = s.queries.ListMessagesBefore(ctx, conversationID, member.ClearedBeforeMessageID, input.BeforeID, limit+1)
	}
	if err != nil {
		return ListMessagesResult{}, err
	}

	hasMore := false
	if int32(len(rows)) > limit {
		hasMore = true
		rows = rows[:limit]
	}

	msgIDs := make([]int64, 0, len(rows))
	for _, m := range rows {
		if m.DeletedAt == nil {
			msgIDs = append(msgIDs, m.ID)
		}
	}
	reactionsByMsg, _ := s.loadReactionsByMessageIDs(ctx, s.queries, msgIDs)

	items := make([]MessageView, 0, len(rows))
	for _, m := range rows {
		view := s.toMessageView(ctx, s.queries, m)
		if m.DeletedAt == nil {
			if groups, ok := reactionsByMsg[m.ID]; ok {
				view.Reactions = groups
			}
		}
		items = append(items, view)
	}

	var peerLastRead int64
	if members, mErr := s.queries.ListActiveMemberUserIDs(ctx, conversationID); mErr == nil {
		for _, uid := range members {
			if uid != actorID {
				if pm, pmErr := s.queries.GetConversationMember(ctx, conversationID, uid); pmErr == nil && pm.LastReadMessageID > peerLastRead {
					peerLastRead = pm.LastReadMessageID
				}
			}
		}
	}

	return ListMessagesResult{
		Items:                 items,
		HasMore:               hasMore,
		PeerLastReadMessageID: peerLastRead,
	}, nil
}

func (s *Service) SendMessage(ctx context.Context, actorID, conversationID int64, input SendMessageInput) (SendMessageResult, error) {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return SendMessageResult{}, err
	}

	cleanBody := s.sanitizePlainText(input.Body)
	runeCount := utf8.RuneCountInString(cleanBody)
	if runeCount == 0 || runeCount > 4000 {
		return SendMessageResult{}, &apperr.AppError{
			Kind:    apperr.KindValidation,
			Message: "Nội dung tin nhắn phải từ 1 đến 4000 ký tự",
		}
	}

	var clientMsgIDPtr *string
	if trimmedID := strings.TrimSpace(input.ClientMsgID); trimmedID != "" {
		clientMsgIDPtr = &trimmedID
	}

	if input.ReplyToMessageID != nil {
		if _, err := s.queries.GetMessageByID(ctx, *input.ReplyToMessageID, conversationID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return SendMessageResult{}, apperr.BadRequest("Tin nhắn trả lời không thuộc cuộc trò chuyện này", err)
			}
			return SendMessageResult{}, err
		}
	}

	var (
		msg        gen.Message
		wasCreated bool
	)

	err := s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		q := s.withTx(tx)
		inserted, err := q.InsertMessage(ctx, gen.InsertMessageParams{
			ConversationID:   conversationID,
			SenderID:         &actorID,
			Kind:             "text",
			Body:             cleanBody,
			ReplyToMessageID: input.ReplyToMessageID,
			Meta:             []byte("{}"),
			ClientMsgID:      clientMsgIDPtr,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) && clientMsgIDPtr != nil {
				existing, gErr := q.GetMessageByClientMsgID(ctx, conversationID, &actorID, clientMsgIDPtr)
				if gErr != nil {
					return gErr
				}
				msg = existing
				wasCreated = false
				return nil
			}
			return err
		}

		msg = inserted
		wasCreated = true
		preview := cleanBody
		if utf8.RuneCountInString(preview) > 140 {
			preview = string([]rune(preview)[:140])
		}
		if err := q.UpdateConversationLastMessage(ctx, conversationID, &msg.ID, preview, &msg.CreatedAt); err != nil {
			return err
		}
		if _, err := q.MarkConversationRead(ctx, conversationID, actorID, msg.ID); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return SendMessageResult{}, err
	}

	view := s.toMessageView(ctx, s.queries, msg)
	if wasCreated {
		members, _ := s.queries.ListActiveMemberUserIDs(ctx, conversationID)
		s.publishEvent(
			ctx,
			nil,
			members,
			realtime.EventMessageCreated,
			map[string]any{"conversation_id": conversationID, "message": view},
			map[string]any{"conversation_id": conversationID, "message_id": msg.ID, "truncated": true},
		)
	}

	return SendMessageResult{Message: view, Created: wasCreated}, nil
}

func (s *Service) DeleteMessage(ctx context.Context, actorID, conversationID, messageID int64) (MessageView, error) {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return MessageView{}, err
	}

	existing, err := s.queries.GetMessageByID(ctx, messageID, conversationID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return MessageView{}, apperr.NotFound("Không tìm thấy tin nhắn", err)
		}
		return MessageView{}, err
	}
	if existing.SenderID == nil || *existing.SenderID != actorID {
		return MessageView{}, apperr.Forbidden("Bạn chỉ có thể thu hồi tin nhắn của chính mình", nil)
	}

	deleted, err := s.queries.SoftDeleteMessage(ctx, messageID, conversationID, &actorID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return s.toMessageView(ctx, s.queries, existing), nil
		}
		return MessageView{}, err
	}
	_ = s.queries.UpdateConversationLastMessage(ctx, conversationID, &deleted.ID, "Message deleted", &deleted.CreatedAt)

	members, _ := s.queries.ListActiveMemberUserIDs(ctx, conversationID)
	s.publishEvent(ctx, nil, members, realtime.EventMessageDeleted, map[string]any{
		"conversation_id": conversationID,
		"message_id":      deleted.ID,
		"deleted_at":      deleted.DeletedAt,
	}, nil)

	return s.toMessageView(ctx, s.queries, deleted), nil
}

func (s *Service) ReactMessage(ctx context.Context, actorID, conversationID, messageID int64, emoji string) (ReactMessageResult, error) {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return ReactMessageResult{}, err
	}

	msg, err := s.queries.GetMessageByID(ctx, messageID, conversationID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ReactMessageResult{}, apperr.NotFound("Tin nhắn không tồn tại", err)
		}
		return ReactMessageResult{}, err
	}
	if msg.DeletedAt != nil {
		return ReactMessageResult{}, apperr.BadRequest("Không thể bày tỏ cảm xúc với tin nhắn đã thu hồi", nil)
	}
	if msg.SenderID != nil && *msg.SenderID == actorID {
		return ReactMessageResult{}, apperr.BadRequest("Không thể bày tỏ cảm xúc với tin nhắn của chính mình", nil)
	}

	cleanEmoji := strings.TrimSpace(emoji)
	if utf8.RuneCountInString(cleanEmoji) > 16 || len(cleanEmoji) > 32 {
		return ReactMessageResult{}, apperr.BadRequest("Emoji không hợp lệ", nil)
	}

	var reactions []ReactionGroup
	runInTx := func(q gen.Querier) error {
		if cleanEmoji == "" {
			if err := q.DeleteMessageReaction(ctx, messageID, actorID); err != nil {
				return err
			}
		} else {
			existing, err := q.GetMessageReactionByUser(ctx, messageID, actorID)
			if err == nil && existing.Emoji == cleanEmoji {
				if err := q.DeleteMessageReaction(ctx, messageID, actorID); err != nil {
					return err
				}
			} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			} else {
				if _, err := q.UpsertMessageReaction(ctx, messageID, actorID, cleanEmoji); err != nil {
					return err
				}
			}
		}

		byMsg, err := s.loadReactionsByMessageIDs(ctx, q, []int64{messageID})
		if err != nil {
			return err
		}
		reactions = byMsg[messageID]
		return nil
	}

	if s.txMgr != nil && s.withTx != nil {
		if err := s.txMgr.WithTx(ctx, func(_ context.Context, tx pgx.Tx) error {
			return runInTx(s.withTx(tx))
		}); err != nil {
			return ReactMessageResult{}, err
		}
	} else {
		if err := runInTx(s.queries); err != nil {
			return ReactMessageResult{}, err
		}
	}

	if reactions == nil {
		reactions = []ReactionGroup{}
	}

	members, _ := s.queries.ListActiveMemberUserIDs(ctx, conversationID)
	s.publishEvent(ctx, nil, members, realtime.EventMessageReactionUpdated, map[string]any{
		"conversation_id": conversationID,
		"message_id":      messageID,
		"reactions":       reactions,
	}, nil)

	return ReactMessageResult{
		MessageID: messageID,
		Reactions: reactions,
	}, nil
}

func (s *Service) loadReactionsByMessageIDs(ctx context.Context, q gen.Querier, messageIDs []int64) (map[int64][]ReactionGroup, error) {
	result := make(map[int64][]ReactionGroup)
	if len(messageIDs) == 0 {
		return result, nil
	}
	rows, err := q.ListMessageReactionsByMessageIDs(ctx, messageIDs)
	if err != nil {
		return nil, err
	}

	type groupKey struct {
		msgID int64
		emoji string
	}
	indexByKey := make(map[groupKey]int)
	for _, r := range rows {
		k := groupKey{msgID: r.MessageID, emoji: r.Emoji}
		if idx, exists := indexByKey[k]; exists {
			result[r.MessageID][idx].UserIDs = append(result[r.MessageID][idx].UserIDs, r.UserID)
		} else {
			indexByKey[k] = len(result[r.MessageID])
			result[r.MessageID] = append(result[r.MessageID], ReactionGroup{
				Emoji:   r.Emoji,
				UserIDs: []int64{r.UserID},
			})
		}
	}
	return result, nil
}

func (s *Service) SetTyping(ctx context.Context, actorID, conversationID int64, isTyping bool) error {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return err
	}
	members, _ := s.queries.ListActiveMemberUserIDs(ctx, conversationID)
	others := make([]int64, 0, len(members))
	for _, uid := range members {
		if uid != actorID {
			others = append(others, uid)
		}
	}
	s.publishEvent(ctx, nil, others, realtime.EventTyping, map[string]any{
		"conversation_id": conversationID,
		"user_id":         actorID,
		"is_typing":       isTyping,
	}, nil)
	return nil
}

func (s *Service) sanitizePlainText(raw string) string {
	if s.sanitizer == nil {
		return strings.TrimSpace(raw)
	}
	return strings.TrimSpace(html.UnescapeString(s.sanitizer.StripAll(raw)))
}

func (s *Service) toMessageView(ctx context.Context, q gen.Querier, m gen.Message) MessageView {
	var sender *UserBrief
	if m.SenderID != nil && s.userReader != nil {
		if u, err := s.userReader.GetByID(ctx, *m.SenderID); err == nil {
			b := s.toUserBrief(u)
			sender = &b
		}
	}

	var replyTo *ReplyPreview
	if m.ReplyToMessageID != nil {
		if rm, err := q.GetMessageByID(ctx, *m.ReplyToMessageID, m.ConversationID); err == nil {
			senderName := "Reader"
			if rm.SenderID != nil && s.userReader != nil {
				if ru, rErr := s.userReader.GetByID(ctx, *rm.SenderID); rErr == nil {
					senderName = ru.Name
				}
			}
			replyTo = &ReplyPreview{
				ID:         rm.ID,
				SenderName: senderName,
				Body:       s.sanitizePlainText(rm.Body),
				Deleted:    rm.DeletedAt != nil,
			}
		}
	}

	meta := make(map[string]any)
	if len(m.Meta) > 0 {
		_ = json.Unmarshal(m.Meta, &meta)
	}

	return MessageView{
		ID:             m.ID,
		ConversationID: m.ConversationID,
		SenderID:       m.SenderID,
		Sender:         sender,
		Kind:           m.Kind,
		Body:           s.sanitizePlainText(m.Body),
		ReplyTo:        replyTo,
		Meta:           meta,
		ClientMsgID:    m.ClientMsgID,
		Deleted:        m.DeletedAt != nil,
		Reactions:      []ReactionGroup{},
		CreatedAt:      m.CreatedAt,
	}
}
