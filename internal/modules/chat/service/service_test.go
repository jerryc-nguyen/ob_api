package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/store/gen"
	"ob_v2/api/internal/platform/apperr"
	"ob_v2/api/internal/platform/mediakit"
	"ob_v2/api/internal/platform/sanitizer"
)

type fakePublisher struct {
	events []publishedEvent
}

type publishedEvent struct {
	recipients []int64
	ev         realtime.Event
}

func (p *fakePublisher) Publish(_ context.Context, _ gen.DBTX, recipients []int64, ev realtime.Event, _ realtime.Event) error {
	p.events = append(p.events, publishedEvent{recipients: recipients, ev: ev})
	return nil
}

type fakeTxManager struct{}

func (m *fakeTxManager) WithTx(ctx context.Context, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return fn(ctx, nil)
}

type fakeUserReader struct {
	users map[int64]contracts.UserSummary
}

func (r *fakeUserReader) GetByID(_ context.Context, id int64) (contracts.UserSummary, error) {
	u, ok := r.users[id]
	if !ok {
		return contracts.UserSummary{}, apperr.NotFound("user not found", nil)
	}
	return u, nil
}

func (r *fakeUserReader) GetByIDs(_ context.Context, ids []int64) (map[int64]contracts.UserSummary, error) {
	out := make(map[int64]contracts.UserSummary, len(ids))
	for _, id := range ids {
		if u, ok := r.users[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

func (r *fakeUserReader) GetBySlug(_ context.Context, slug string) (contracts.UserSummary, error) {
	for _, u := range r.users {
		if u.Slug == slug {
			return u, nil
		}
	}
	return contracts.UserSummary{}, apperr.NotFound("user not found", nil)
}

type fakeQuerier struct {
	gen.Querier
	conversations map[int64]gen.Conversation
	members       map[string]gen.ConversationMember
	messages      map[int64]gen.Message
	reactions     map[string]gen.MessageReaction
	listReactErr  error
	nextConvID    int64
	nextMsgID     int64
	nextReactID   int64
	searchUsersFn func(ctx context.Context, actorID int64, pattern string, limit int32) ([]gen.SearchChatUsersRow, error)
}

func (q *fakeQuerier) SearchChatUsers(ctx context.Context, id int64, pattern string, limit int32) ([]gen.SearchChatUsersRow, error) {
	if q.searchUsersFn != nil {
		return q.searchUsersFn(ctx, id, pattern, limit)
	}
	return []gen.SearchChatUsersRow{}, nil
}

func newFakeQuerier() *fakeQuerier {
	return &fakeQuerier{
		conversations: make(map[int64]gen.Conversation),
		members:       make(map[string]gen.ConversationMember),
		messages:      make(map[int64]gen.Message),
		reactions:     make(map[string]gen.MessageReaction),
		nextConvID:    100,
		nextMsgID:     1000,
		nextReactID:   5000,
	}
}

func reactionKey(messageID, userID int64) string {
	return string(rune(messageID)) + ":" + string(rune(userID))
}

func (q *fakeQuerier) GetMessageReactionByUser(_ context.Context, messageID int64, userID int64) (gen.MessageReaction, error) {
	r, ok := q.reactions[reactionKey(messageID, userID)]
	if !ok {
		return gen.MessageReaction{}, pgx.ErrNoRows
	}
	return r, nil
}

func (q *fakeQuerier) UpsertMessageReaction(_ context.Context, messageID int64, userID int64, emoji string) (gen.MessageReaction, error) {
	key := reactionKey(messageID, userID)
	now := time.Now()
	if r, ok := q.reactions[key]; ok {
		r.Emoji = emoji
		r.UpdatedAt = now
		q.reactions[key] = r
		return r, nil
	}
	q.nextReactID++
	r := gen.MessageReaction{
		ID:        q.nextReactID,
		MessageID: messageID,
		UserID:    userID,
		Emoji:     emoji,
		CreatedAt: now,
		UpdatedAt: now,
	}
	q.reactions[key] = r
	return r, nil
}

func (q *fakeQuerier) DeleteMessageReaction(_ context.Context, messageID int64, userID int64) error {
	delete(q.reactions, reactionKey(messageID, userID))
	return nil
}

func (q *fakeQuerier) ListMessageReactionsByMessageIDs(_ context.Context, messageIDs []int64) ([]gen.MessageReaction, error) {
	if q.listReactErr != nil {
		return nil, q.listReactErr
	}
	idSet := make(map[int64]bool, len(messageIDs))
	for _, id := range messageIDs {
		idSet[id] = true
	}
	out := make([]gen.MessageReaction, 0)
	for _, r := range q.reactions {
		if idSet[r.MessageID] {
			out = append(out, r)
		}
	}
	return out, nil
}

func memberKey(convID, userID int64) string {
	return string(rune(convID)) + ":" + string(rune(userID))
}

func (q *fakeQuerier) GetConversationByDirectKey(_ context.Context, directKey *string) (gen.Conversation, error) {
	for _, c := range q.conversations {
		if c.DirectKey != nil && directKey != nil && *c.DirectKey == *directKey {
			return c, nil
		}
	}
	return gen.Conversation{}, pgx.ErrNoRows
}

func (q *fakeQuerier) CreateDirectConversation(_ context.Context, directKey *string, creatorID *int64) (gen.Conversation, error) {
	for _, c := range q.conversations {
		if c.DirectKey != nil && directKey != nil && *c.DirectKey == *directKey {
			return gen.Conversation{}, pgx.ErrNoRows
		}
	}
	q.nextConvID++
	now := time.Now()
	c := gen.Conversation{
		ID:           q.nextConvID,
		Kind:         "direct",
		DirectKey:    directKey,
		CreatorID:    creatorID,
		MembersCount: 2,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	q.conversations[c.ID] = c
	return c, nil
}

func (q *fakeQuerier) UpsertConversationMember(_ context.Context, convID, userID int64, role string) error {
	key := memberKey(convID, userID)
	m, ok := q.members[key]
	if !ok {
		m = gen.ConversationMember{ConversationID: convID, UserID: userID, Role: role, Status: "active"}
	} else {
		m.Status = "active"
	}
	q.members[key] = m
	return nil
}

func (q *fakeQuerier) GetConversationMember(_ context.Context, convID, userID int64) (gen.ConversationMember, error) {
	m, ok := q.members[memberKey(convID, userID)]
	if !ok {
		return gen.ConversationMember{}, pgx.ErrNoRows
	}
	return m, nil
}

func (q *fakeQuerier) ListActiveMemberUserIDs(_ context.Context, convID int64) ([]int64, error) {
	var out []int64
	for _, m := range q.members {
		if m.ConversationID == convID && m.Status == "active" {
			out = append(out, m.UserID)
		}
	}
	return out, nil
}

func (q *fakeQuerier) GetMessageByID(_ context.Context, id, convID int64) (gen.Message, error) {
	m, ok := q.messages[id]
	if !ok || m.ConversationID != convID {
		return gen.Message{}, pgx.ErrNoRows
	}
	return m, nil
}

func (q *fakeQuerier) GetMessageByClientMsgID(_ context.Context, convID int64, senderID *int64, clientMsgID *string) (gen.Message, error) {
	for _, m := range q.messages {
		if m.ConversationID == convID && m.SenderID != nil && senderID != nil && *m.SenderID == *senderID && m.ClientMsgID != nil && clientMsgID != nil && *m.ClientMsgID == *clientMsgID {
			return m, nil
		}
	}
	return gen.Message{}, pgx.ErrNoRows
}

func (q *fakeQuerier) InsertMessage(_ context.Context, arg gen.InsertMessageParams) (gen.Message, error) {
	if arg.ClientMsgID != nil && arg.SenderID != nil {
		if _, err := q.GetMessageByClientMsgID(context.Background(), arg.ConversationID, arg.SenderID, arg.ClientMsgID); err == nil {
			return gen.Message{}, pgx.ErrNoRows
		}
	}
	q.nextMsgID++
	now := time.Now()
	m := gen.Message{
		ID:               q.nextMsgID,
		ConversationID:   arg.ConversationID,
		SenderID:         arg.SenderID,
		Kind:             arg.Kind,
		Body:             arg.Body,
		ReplyToMessageID: arg.ReplyToMessageID,
		Meta:             arg.Meta,
		ClientMsgID:      arg.ClientMsgID,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	q.messages[m.ID] = m
	return m, nil
}

func (q *fakeQuerier) UpdateConversationLastMessage(_ context.Context, convID int64, msgID *int64, preview string, at *time.Time) error {
	c := q.conversations[convID]
	c.LastMessageID = msgID
	c.LastMessagePreview = preview
	c.LastMessageAt = at
	q.conversations[convID] = c
	return nil
}

func (q *fakeQuerier) MarkConversationRead(_ context.Context, convID, userID, msgID int64) (int64, error) {
	key := memberKey(convID, userID)
	m := q.members[key]
	if msgID > m.LastReadMessageID {
		m.LastReadMessageID = msgID
	}
	q.members[key] = m
	return m.LastReadMessageID, nil
}

func (q *fakeQuerier) SoftDeleteMessage(_ context.Context, id, convID int64, senderID *int64) (gen.Message, error) {
	m, ok := q.messages[id]
	if !ok || m.ConversationID != convID || m.SenderID == nil || senderID == nil || *m.SenderID != *senderID || m.DeletedAt != nil {
		return gen.Message{}, pgx.ErrNoRows
	}
	now := time.Now()
	m.DeletedAt = &now
	m.Body = ""
	m.Meta = []byte("{}")
	q.messages[id] = m
	return m, nil
}

func (q *fakeQuerier) CountTotalUnreadConversations(_ context.Context, userID int64) (int64, error) {
	var total int64
	for _, c := range q.conversations {
		m, ok := q.members[memberKey(c.ID, userID)]
		if !ok || m.Status != "active" {
			continue
		}
		for _, msg := range q.messages {
			if msg.ConversationID == c.ID && msg.ID > m.LastReadMessageID && msg.ID > m.ClearedBeforeMessageID && msg.DeletedAt == nil && (msg.SenderID == nil || *msg.SenderID != userID) {
				total++
				break
			}
		}
	}
	return total, nil
}

func (q *fakeQuerier) ListConversationsForUser(_ context.Context, userID int64, beforeAt *time.Time, beforeID int64, limit int32, pattern string, unreadOnly bool) ([]gen.ListConversationsForUserRow, error) {
	var out []gen.ListConversationsForUserRow
	for _, c := range q.conversations {
		m, ok := q.members[memberKey(c.ID, userID)]
		if !ok || m.Status != "active" {
			continue
		}
		if beforeID > 0 && c.ID >= beforeID {
			continue
		}
		out = append(out, gen.ListConversationsForUserRow{
			ID:                 c.ID,
			Kind:               c.Kind,
			DirectKey:          c.DirectKey,
			LastMessageID:      c.LastMessageID,
			LastMessagePreview: c.LastMessagePreview,
			LastMessageAt:      c.LastMessageAt,
			MembersCount:       c.MembersCount,
			CreatedAt:          c.CreatedAt,
			UpdatedAt:          c.UpdatedAt,
			LastReadMessageID:  m.LastReadMessageID,
		})
	}
	return out, nil
}

func (q *fakeQuerier) ListMessagesAfter(_ context.Context, convID, clearedBefore, afterID int64, limit int32) ([]gen.Message, error) {
	var out []gen.Message
	for _, m := range q.messages {
		if m.ConversationID == convID && m.ID > clearedBefore && m.ID > afterID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (q *fakeQuerier) ListMessagesBefore(_ context.Context, convID, clearedBefore, beforeID int64, limit int32) ([]gen.Message, error) {
	var out []gen.Message
	for _, m := range q.messages {
		if m.ConversationID == convID && m.ID > clearedBefore && (beforeID == 0 || m.ID < beforeID) {
			out = append(out, m)
		}
	}
	return out, nil
}

func newTestService() (*Service, *fakeQuerier, *fakePublisher) {
	q := newFakeQuerier()
	pub := &fakePublisher{}
	users := &fakeUserReader{
		users: map[int64]contracts.UserSummary{
			1: {ID: 1, Name: "Minh Anh", Slug: "minhanh"},
			2: {ID: 2, Name: "Lan Chi", Slug: "lanchi"},
			3: {ID: 3, Name: "Outsider", Slug: "outsider"},
		},
	}
	svc := New(
		q,
		func(_ pgx.Tx) gen.Querier { return q },
		&fakeTxManager{},
		users,
		sanitizer.New(),
		pub,
	)
	return svc, q, pub
}

func TestService_DirectCreateValidationAndIdempotency(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	_, err := svc.GetOrCreateDirect(ctx, 1, 1)
	appE, ok := apperr.As(err)
	require.True(t, ok)
	assert.Equal(t, apperr.KindBadRequest, appE.Kind)

	_, err = svc.GetOrCreateDirect(ctx, 1, 999)
	appE, ok = apperr.As(err)
	require.True(t, ok)
	assert.Equal(t, apperr.KindNotFound, appE.Kind)

	c1, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)
	c2, err := svc.GetOrCreateDirect(ctx, 2, 1)
	require.NoError(t, err)
	assert.Equal(t, c1.ID, c2.ID)
	assert.Equal(t, "direct", c1.Kind)
}

func TestService_SendMessageIdempotencyAndValidation(t *testing.T) {
	svc, _, pub := newTestService()
	ctx := context.Background()
	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	// Non-member forbidden
	_, err = svc.SendMessage(ctx, 3, conv.ID, SendMessageInput{ClientMsgID: "c1", Body: "hi"})
	appE, ok := apperr.As(err)
	require.True(t, ok)
	assert.Equal(t, apperr.KindForbidden, appE.Kind)

	// Empty or > 4000 runes rejected
	_, err = svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{ClientMsgID: "c1", Body: "   "})
	appE, ok = apperr.As(err)
	require.True(t, ok)
	assert.Equal(t, apperr.KindValidation, appE.Kind)

	_, err = svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{ClientMsgID: "c1", Body: strings.Repeat("a", 4001)})
	appE, ok = apperr.As(err)
	require.True(t, ok)
	assert.Equal(t, apperr.KindValidation, appE.Kind)

	// Valid send + idempotent replay
	res1, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{ClientMsgID: "c-unique", Body: `I'm reading "Dune" & <b>loving</b> it`})
	require.NoError(t, err)
	assert.True(t, res1.Created)
	assert.Equal(t, `I'm reading "Dune" & loving it`, res1.Message.Body)
	assert.Len(t, pub.events, 1)
	assert.Equal(t, realtime.EventMessageCreated, pub.events[0].ev.Type)

	res2, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{ClientMsgID: "c-unique", Body: `I'm reading "Dune" & <b>loving</b> it`})
	require.NoError(t, err)
	assert.False(t, res2.Created)
	assert.Equal(t, res1.Message.ID, res2.Message.ID)
	assert.Len(t, pub.events, 1) // no double emit
}

func TestService_DeleteMarkReadAndCatchUp(t *testing.T) {
	svc, _, pub := newTestService()
	ctx := context.Background()
	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{ClientMsgID: "c1", Body: "Secret"})
	require.NoError(t, err)

	// Other member cannot delete
	_, err = svc.DeleteMessage(ctx, 2, conv.ID, sent.Message.ID)
	appE, ok := apperr.As(err)
	require.True(t, ok)
	assert.Equal(t, apperr.KindForbidden, appE.Kind)

	// Sender deletes cleanly
	deleted, err := svc.DeleteMessage(ctx, 1, conv.ID, sent.Message.ID)
	require.NoError(t, err)
	assert.True(t, deleted.Deleted)
	assert.Equal(t, "", deleted.Body)
	assert.Equal(t, realtime.EventMessageDeleted, pub.events[len(pub.events)-1].ev.Type)

	// MarkRead emits conversation.read
	readRes, err := svc.MarkRead(ctx, 2, conv.ID, sent.Message.ID)
	require.NoError(t, err)
	assert.Equal(t, sent.Message.ID, readRes.LastReadMessageID)
	assert.Equal(t, realtime.EventConversationRead, pub.events[len(pub.events)-1].ev.Type)

	// ListMessages after_id catch-up
	listRes, err := svc.ListMessages(ctx, 2, conv.ID, ListMessagesInput{AfterID: 0, Limit: 30})
	require.NoError(t, err)
	require.Len(t, listRes.Items, 1)
	assert.True(t, listRes.Items[0].Deleted)
}

func TestSearchUsers_ExcludesActorAndEscapesWildcards(t *testing.T) {
	svc, q, _ := newTestService()
	ctx := context.Background()

	var capturedPattern string
	var capturedLimit int32
	q.searchUsersFn = func(_ context.Context, actorID int64, pattern string, limit int32) ([]gen.SearchChatUsersRow, error) {
		assert.Equal(t, int64(1), actorID)
		capturedPattern = pattern
		capturedLimit = limit
		return []gen.SearchChatUsersRow{
			{ID: 2, Name: "Lan Chi", Slug: "lan-chi", AvatarUrl: "https://img/2.png"},
		}, nil
	}

	users, err := svc.SearchUsers(ctx, 1, " 100%_lan ", 200)
	require.NoError(t, err)
	assert.Equal(t, `%100\%\_lan%`, capturedPattern)
	assert.Equal(t, int32(20), capturedLimit)
	require.Len(t, users, 1)
	assert.Equal(t, int64(2), users[0].ID)
	assert.Equal(t, "Lan Chi", users[0].Name)

	// Empty query passes empty pattern and defaults limit to 20
	_, err = svc.SearchUsers(ctx, 1, "   ", 0)
	require.NoError(t, err)
	assert.Equal(t, "", capturedPattern)
	assert.Equal(t, int32(20), capturedLimit)
}

func TestService_SanitizesLegacyHTMLOnRead(t *testing.T) {
	svc, q, _ := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	senderID := int64(1)
	parentID := int64(100)
	childID := int64(101)
	q.messages[parentID] = gen.Message{
		ID:             parentID,
		ConversationID: conv.ID,
		SenderID:       &senderID,
		Kind:           "text",
		Body:           `<p>Tin nhắn gốc &amp; <b>đậm</b></p>`,
	}
	q.messages[childID] = gen.Message{
		ID:               childID,
		ConversationID:   conv.ID,
		SenderID:         &senderID,
		Kind:             "text",
		Body:             `<p>e đang online obook hã?</p><script>alert(1)</script>`,
		ReplyToMessageID: &parentID,
	}
	c := q.conversations[conv.ID]
	c.LastMessageID = &childID
	c.LastMessagePreview = `<p>e đang online obook hã?</p>`
	q.conversations[conv.ID] = c

	listRes, err := svc.ListMessages(ctx, 2, conv.ID, ListMessagesInput{Limit: 30})
	require.NoError(t, err)
	require.Len(t, listRes.Items, 2)
	assert.Equal(t, `Tin nhắn gốc & đậm`, listRes.Items[0].Body)
	assert.Equal(t, `e đang online obook hã?`, listRes.Items[1].Body)
	require.NotNil(t, listRes.Items[1].ReplyTo)
	assert.Equal(t, `Tin nhắn gốc & đậm`, listRes.Items[1].ReplyTo.Body)

	convsRes, err := svc.ListConversations(ctx, 2, ListConversationsInput{Limit: 20})
	require.NoError(t, err)
	require.Len(t, convsRes.Items, 1)
	assert.Equal(t, `e đang online obook hã?`, convsRes.Items[0].LastMessagePreview)

	directRes, err := svc.GetOrCreateDirect(ctx, 2, 1)
	require.NoError(t, err)
	assert.Equal(t, `e đang online obook hã?`, directRes.LastMessagePreview)
}

func TestReactMessage_ToggleAndReplace(t *testing.T) {
	svc, _, pub := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "Hello peer"})
	require.NoError(t, err)

	// User 2 reacts ❤️
	res1, err := svc.ReactMessage(ctx, 2, conv.ID, sent.Message.ID, "❤️")
	require.NoError(t, err)
	assert.Equal(t, sent.Message.ID, res1.MessageID)
	require.Len(t, res1.Reactions, 1)
	assert.Equal(t, ReactionGroup{Emoji: "❤️", UserIDs: []int64{2}}, res1.Reactions[0])

	// User 2 replaces with 😆
	res2, err := svc.ReactMessage(ctx, 2, conv.ID, sent.Message.ID, "😆")
	require.NoError(t, err)
	require.Len(t, res2.Reactions, 1)
	assert.Equal(t, ReactionGroup{Emoji: "😆", UserIDs: []int64{2}}, res2.Reactions[0])

	// User 2 clicks 😆 again -> toggles off
	res3, err := svc.ReactMessage(ctx, 2, conv.ID, sent.Message.ID, "😆")
	require.NoError(t, err)
	assert.Empty(t, res3.Reactions)

	// SSE events published for each reaction change
	var reactEvents int
	for _, ev := range pub.events {
		if ev.ev.Type == realtime.EventMessageReactionUpdated {
			reactEvents++
		}
	}
	assert.Equal(t, 3, reactEvents)
}

func TestReactMessage_RejectsOwnMessage(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "Own msg"})
	require.NoError(t, err)

	_, err = svc.ReactMessage(ctx, 1, conv.ID, sent.Message.ID, "❤️")
	require.Error(t, err)
}

func TestReactMessage_RejectsDeletedMessage(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "To delete"})
	require.NoError(t, err)
	_, err = svc.DeleteMessage(ctx, 1, conv.ID, sent.Message.ID)
	require.NoError(t, err)

	_, err = svc.ReactMessage(ctx, 2, conv.ID, sent.Message.ID, "❤️")
	require.Error(t, err)
}

func TestListMessages_IncludesAggregatedReactions(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	m1, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "Msg 1"})
	require.NoError(t, err)
	m2, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "Msg 2"})
	require.NoError(t, err)

	_, err = svc.ReactMessage(ctx, 2, conv.ID, m1.Message.ID, "👍")
	require.NoError(t, err)

	listRes, err := svc.ListMessages(ctx, 2, conv.ID, ListMessagesInput{Limit: 30})
	require.NoError(t, err)
	require.Len(t, listRes.Items, 2)

	byID := make(map[int64]MessageView)
	for _, item := range listRes.Items {
		byID[item.ID] = item
	}
	require.NotNil(t, byID[m2.Message.ID].Reactions)
	assert.Empty(t, byID[m2.Message.ID].Reactions)
	require.Len(t, byID[m1.Message.ID].Reactions, 1)
	assert.Equal(t, ReactionGroup{Emoji: "👍", UserIDs: []int64{2}}, byID[m1.Message.ID].Reactions[0])
}

func TestReactMessage_PropagatesReadErrorWithoutBroadcasting(t *testing.T) {
	svc, q, pub := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "Hello"})
	require.NoError(t, err)

	q.listReactErr = assert.AnError
	_, err = svc.ReactMessage(ctx, 2, conv.ID, sent.Message.ID, "❤️")
	require.Error(t, err)

	for _, ev := range pub.events {
		assert.NotEqual(t, realtime.EventMessageReactionUpdated, ev.ev.Type)
	}
}

func TestListMessages_HidesReactionsOnDeletedMessages(t *testing.T) {
	svc, _, _ := newTestService()
	ctx := context.Background()

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "To delete"})
	require.NoError(t, err)

	_, err = svc.ReactMessage(ctx, 2, conv.ID, sent.Message.ID, "❤️")
	require.NoError(t, err)

	_, err = svc.DeleteMessage(ctx, 1, conv.ID, sent.Message.ID)
	require.NoError(t, err)

	listRes, err := svc.ListMessages(ctx, 2, conv.ID, ListMessagesInput{Limit: 30})
	require.NoError(t, err)
	require.Len(t, listRes.Items, 1)
	assert.True(t, listRes.Items[0].Deleted)
	assert.Empty(t, listRes.Items[0].Reactions)
}

func TestService_ResolvesRelativeAvatarURLs(t *testing.T) {
	q := newFakeQuerier()
	pub := &fakePublisher{}
	users := &fakeUserReader{
		users: map[int64]contracts.UserSummary{
			1: {ID: 1, Name: "Minh Anh", Slug: "minhanh", AvatarURL: "uploads/avatars/1/a.png"},
			2: {ID: 2, Name: "Lan Chi", Slug: "lanchi", AvatarURL: "uploads/avatars/2/b.png"},
		},
	}
	svc := New(
		q,
		func(_ pgx.Tx) gen.Querier { return q },
		&fakeTxManager{},
		users,
		sanitizer.New(),
		pub,
	)
	svc.SetPhotoHost("https://cdn.example.com")
	ctx := context.Background()

	q.searchUsersFn = func(_ context.Context, _ int64, _ string, _ int32) ([]gen.SearchChatUsersRow, error) {
		return []gen.SearchChatUsersRow{
			{ID: 2, Name: "Lan Chi", Slug: "lanchi", AvatarUrl: "uploads/avatars/2/b.png"},
			{ID: 3, Name: "OAuth User", Slug: "oauth", AvatarUrl: "https://lh3.googleusercontent.com/photo.jpg"},
		}, nil
	}
	found, err := svc.SearchUsers(ctx, 1, "lan", 10)
	require.NoError(t, err)
	require.Len(t, found, 2)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/2/b.png", found[0].AvatarURL)
	assert.Equal(t, "https://lh3.googleusercontent.com/photo.jpg", found[1].AvatarURL)

	conv, err := svc.GetOrCreateDirect(ctx, 1, 2)
	require.NoError(t, err)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/2/b.png", conv.AvatarURL)
	require.NotNil(t, conv.Peer)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/2/b.png", conv.Peer.AvatarURL)

	convs, err := svc.ListConversations(ctx, 1, ListConversationsInput{Limit: 10})
	require.NoError(t, err)
	require.Len(t, convs.Items, 1)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/2/b.png", convs.Items[0].AvatarURL)
	require.NotNil(t, convs.Items[0].Peer)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/2/b.png", convs.Items[0].Peer.AvatarURL)

	sent, err := svc.SendMessage(ctx, 1, conv.ID, SendMessageInput{Body: "Hi"})
	require.NoError(t, err)
	require.NotNil(t, sent.Message.Sender)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/1/a.png", sent.Message.Sender.AvatarURL)

	// AvatarPresenter replaces googleusercontent and facebook.com URLs with defaults
	svc.SetAvatarPresenter(mediakit.NewAvatarPresenter("https://cdn.example.com", mediakit.DefaultAvatars{
		FB: "https://cdn.example.com/fb_avatar.png",
		GG: "https://cdn.example.com/gg_avatar.png",
	}))
	q.searchUsersFn = func(_ context.Context, _ int64, _ string, _ int32) ([]gen.SearchChatUsersRow, error) {
		return []gen.SearchChatUsersRow{
			{ID: 2, Name: "GG", Slug: "gg", AvatarUrl: "https://lh3.googleusercontent.com/photo.jpg"},
			{ID: 3, Name: "FB", Slug: "fb", AvatarUrl: "http://graph.facebook.com/123/picture"},
			{ID: 4, Name: "Uploaded", Slug: "up", AvatarUrl: "uploads/avatars/4/a.png"},
		}, nil
	}
	foundWithDefaults, err := svc.SearchUsers(ctx, 1, "", 10)
	require.NoError(t, err)
	require.Len(t, foundWithDefaults, 3)
	assert.Equal(t, "https://cdn.example.com/gg_avatar.png", foundWithDefaults[0].AvatarURL)
	assert.Equal(t, "https://cdn.example.com/fb_avatar.png", foundWithDefaults[1].AvatarURL)
	assert.Equal(t, "https://cdn.example.com/uploads/avatars/4/a.png", foundWithDefaults[2].AvatarURL)
}
