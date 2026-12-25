package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/mediakit"
)

type ListConversationsInput struct {
	Query      string
	UnreadOnly bool
	BeforeAt   *time.Time
	BeforeID   int64
	Limit      int32
}

type ListConversationsResult struct {
	Items        []ConversationView `json:"items"`
	NextBeforeAt *time.Time         `json:"next_before_at"`
	NextBeforeID *int64             `json:"next_before_id"`
	TotalUnread  int                `json:"total_unread"`
}

type MarkReadResult struct {
	ConversationID    int64 `json:"conversation_id"`
	LastReadMessageID int64 `json:"last_read_message_id"`
	TotalUnread       int   `json:"total_unread"`
}

func escapeLikePattern(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + replacer.Replace(trimmed) + "%"
}

func (s *Service) SearchUsers(ctx context.Context, actorID int64, query string, limit int32) ([]UserBrief, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	pattern := escapeLikePattern(query)
	rows, err := s.queries.SearchChatUsers(ctx, actorID, pattern, limit)
	if err != nil {
		return nil, err
	}
	out := make([]UserBrief, 0, len(rows))
	for _, r := range rows {
		out = append(out, UserBrief{
			ID:        r.ID,
			Name:      r.Name,
			Slug:      r.Slug,
			AvatarURL: mediakit.ResolveURL(s.photoHost, r.AvatarUrl),
		})
	}
	return out, nil
}

func (s *Service) ListConversations(ctx context.Context, actorID int64, input ListConversationsInput) (ListConversationsResult, error) {
	limit := input.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	pattern := escapeLikePattern(input.Query)
	rows, err := s.queries.ListConversationsForUser(ctx, actorID, input.BeforeAt, input.BeforeID, limit+1, pattern, input.UnreadOnly)
	if err != nil {
		return ListConversationsResult{}, err
	}

	var (
		nextBeforeID *int64
		nextBeforeAt *time.Time
	)
	if int32(len(rows)) > limit {
		last := rows[limit-1]
		nextBeforeID = &last.ID
		ts := last.CreatedAt
		if last.LastMessageAt != nil {
			ts = *last.LastMessageAt
		}
		nextBeforeAt = &ts
		rows = rows[:limit]
	}

	now := time.Now()
	items := make([]ConversationView, 0, len(rows))

	for _, r := range rows {
		var peer *UserBrief
		if r.Kind == "direct" {
			members, mErr := s.queries.ListActiveMemberUserIDs(ctx, r.ID)
			if mErr == nil {
				for _, uid := range members {
					if uid != actorID && s.userReader != nil {
						if u, uErr := s.userReader.GetByID(ctx, uid); uErr == nil {
							b := s.toUserBrief(u)
							peer = &b
						}
						break
					}
				}
			}
		}

		title := r.Title
		avatarURL := mediakit.ResolveURL(s.photoHost, r.AvatarUrl)
		if peer != nil && title == "" {
			title = peer.Name
			if avatarURL == "" {
				avatarURL = peer.AvatarURL
			}
		}

		muted := r.MutedUntil != nil && r.MutedUntil.After(now)

		items = append(items, ConversationView{
			ID:                    r.ID,
			Kind:                  r.Kind,
			Title:                 title,
			AvatarURL:             avatarURL,
			Peer:                  peer,
			LastMessageID:         r.LastMessageID,
			LastMessagePreview:    s.sanitizePlainText(r.LastMessagePreview),
			LastMessageAt:         r.LastMessageAt,
			UnreadCount:           r.UnreadCount,
			Muted:                 muted,
			PeerLastReadMessageID: r.PeerLastReadMessageID,
			MembersCount:          r.MembersCount,
		})
	}

	totalUnread, err := s.queries.CountTotalUnreadConversations(ctx, actorID)
	if err != nil {
		return ListConversationsResult{}, err
	}

	return ListConversationsResult{
		Items:        items,
		NextBeforeAt: nextBeforeAt,
		NextBeforeID: nextBeforeID,
		TotalUnread:  int(totalUnread),
	}, nil
}

func (s *Service) GetOrCreateDirect(ctx context.Context, actorID, targetUserID int64) (ConversationView, error) {
	if actorID <= 0 || targetUserID <= 0 || actorID == targetUserID {
		return ConversationView{}, apperr.BadRequest("Không thể tạo cuộc trò chuyện với chính mình", nil)
	}

	targetUser, err := s.userReader.GetByID(ctx, targetUserID)
	if err != nil {
		return ConversationView{}, err
	}

	dk := directKey(actorID, targetUserID)
	var conv gen.Conversation

	err = s.txMgr.WithTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		q := s.withTx(tx)
		created, cErr := q.CreateDirectConversation(ctx, &dk, &actorID)
		if cErr != nil {
			if !errors.Is(cErr, pgx.ErrNoRows) {
				return cErr
			}
			existing, gErr := q.GetConversationByDirectKey(ctx, &dk)
			if gErr != nil {
				return gErr
			}
			conv = existing
		} else {
			conv = created
		}

		if err := q.UpsertConversationMember(ctx, conv.ID, actorID, "owner"); err != nil {
			return err
		}
		if err := q.UpsertConversationMember(ctx, conv.ID, targetUserID, "member"); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return ConversationView{}, err
	}

	var (
		muted        bool
		peerLastRead int64
	)
	if peerMember, pmErr := s.queries.GetConversationMember(ctx, conv.ID, targetUserID); pmErr == nil {
		peerLastRead = peerMember.LastReadMessageID
	}
	if myMember, mmErr := s.queries.GetConversationMember(ctx, conv.ID, actorID); mmErr == nil {
		muted = myMember.MutedUntil != nil && myMember.MutedUntil.After(time.Now())
	}

	peer := s.toUserBrief(targetUser)
	return ConversationView{
		ID:                    conv.ID,
		Kind:                  conv.Kind,
		Title:                 peer.Name,
		AvatarURL:             peer.AvatarURL,
		Peer:                  &peer,
		LastMessageID:         conv.LastMessageID,
		LastMessagePreview:    s.sanitizePlainText(conv.LastMessagePreview),
		LastMessageAt:         conv.LastMessageAt,
		UnreadCount:           0,
		Muted:                 muted,
		PeerLastReadMessageID: peerLastRead,
		MembersCount:          conv.MembersCount,
	}, nil
}

func (s *Service) MarkRead(ctx context.Context, actorID, conversationID, lastReadMessageID int64) (MarkReadResult, error) {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return MarkReadResult{}, err
	}
	if lastReadMessageID < 0 {
		lastReadMessageID = 0
	}

	updatedID, err := s.queries.MarkConversationRead(ctx, conversationID, actorID, lastReadMessageID)
	if err != nil {
		return MarkReadResult{}, err
	}

	members, _ := s.queries.ListActiveMemberUserIDs(ctx, conversationID)
	s.publishEvent(ctx, nil, members, realtime.EventConversationRead, map[string]any{
		"conversation_id":      conversationID,
		"user_id":              actorID,
		"last_read_message_id": updatedID,
		"read_at":              time.Now().UTC(),
	}, nil)

	totalUnread, _ := s.queries.CountTotalUnreadConversations(ctx, actorID)
	return MarkReadResult{
		ConversationID:    conversationID,
		LastReadMessageID: updatedID,
		TotalUnread:       int(totalUnread),
	}, nil
}

func (s *Service) ClearHistory(ctx context.Context, actorID, conversationID int64) (int64, error) {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return 0, err
	}
	return s.queries.ClearConversationHistory(ctx, conversationID, actorID)
}

func (s *Service) SetMuted(ctx context.Context, actorID, conversationID int64, muted bool) (*time.Time, error) {
	if _, err := s.requireActiveMember(ctx, s.queries, conversationID, actorID); err != nil {
		return nil, err
	}
	var mutedUntil *time.Time
	if muted {
		t := time.Now().Add(365 * 24 * time.Hour)
		mutedUntil = &t
	}
	return s.queries.SetConversationMuted(ctx, conversationID, actorID, mutedUntil)
}
