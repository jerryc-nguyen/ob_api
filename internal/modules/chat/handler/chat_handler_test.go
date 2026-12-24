package handler

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"ob_v2/api/internal/contracts"
	"ob_v2/api/internal/modules/chat/realtime"
	"ob_v2/api/internal/modules/chat/service"
	"ob_v2/api/internal/platform/apperr"
)

type fakeVerifier struct{}

func (v fakeVerifier) Verify(token string) (contracts.Actor, error) {
	if token == "user-1" {
		return contracts.Actor{UserID: 1, Role: "owner"}, nil
	}
	return contracts.Actor{}, assert.AnError
}

type fakeChatService struct {
	sentCount int
	tickets   map[string]int64
	lastList  service.ListConversationsInput
	lastReact struct {
		convID int64
		msgID  int64
		emoji  string
	}
}

func (f *fakeChatService) CreateSSETicket(_ context.Context, userID int64) (service.SSETicketView, error) {
	if f.tickets == nil {
		f.tickets = map[string]int64{}
	}
	token := "ticket-1"
	f.tickets[token] = userID
	return service.SSETicketView{Ticket: token, ExpiresIn: 30}, nil
}

func (f *fakeChatService) ConsumeSSETicket(_ context.Context, ticket string) (int64, error) {
	uid, ok := f.tickets[ticket]
	if !ok {
		return 0, apperr.Unauthorized("invalid ticket", nil)
	}
	delete(f.tickets, ticket)
	return uid, nil
}

func (f *fakeChatService) SearchUsers(_ context.Context, _ int64, _ string, _ int32) ([]service.UserBrief, error) {
	return []service.UserBrief{{ID: 2, Name: "Lan Chi", Slug: "lan-chi"}}, nil
}

func (f *fakeChatService) ListConversations(_ context.Context, _ int64, input service.ListConversationsInput) (service.ListConversationsResult, error) {
	f.lastList = input
	return service.ListConversationsResult{Items: []service.ConversationView{}, TotalUnread: 0}, nil
}

func (f *fakeChatService) GetOrCreateDirect(_ context.Context, _, targetID int64) (service.ConversationView, error) {
	return service.ConversationView{ID: 10, Kind: "direct", Title: "Lan Chi", MembersCount: 2}, nil
}

func (f *fakeChatService) ListMessages(_ context.Context, _, _ int64, _ service.ListMessagesInput) (service.ListMessagesResult, error) {
	return service.ListMessagesResult{Items: []service.MessageView{}}, nil
}

func (f *fakeChatService) SendMessage(_ context.Context, actorID, convID int64, input service.SendMessageInput) (service.SendMessageResult, error) {
	f.sentCount++
	created := f.sentCount == 1
	return service.SendMessageResult{
		Created: created,
		Message: service.MessageView{
			ID:             99,
			ConversationID: convID,
			SenderID:       &actorID,
			Kind:           "text",
			Body:           input.Body,
			ClientMsgID:    &input.ClientMsgID,
		},
	}, nil
}

func (f *fakeChatService) DeleteMessage(_ context.Context, actorID, convID, msgID int64) (service.MessageView, error) {
	return service.MessageView{ID: msgID, ConversationID: convID, SenderID: &actorID, Deleted: true}, nil
}

func (f *fakeChatService) ReactMessage(_ context.Context, actorID, convID, msgID int64, emoji string) (service.ReactMessageResult, error) {
	f.lastReact.convID = convID
	f.lastReact.msgID = msgID
	f.lastReact.emoji = emoji
	return service.ReactMessageResult{
		MessageID: msgID,
		Reactions: []service.ReactionGroup{{Emoji: emoji, UserIDs: []int64{actorID}}},
	}, nil
}

func (f *fakeChatService) MarkRead(_ context.Context, _, convID, msgID int64) (service.MarkReadResult, error) {
	return service.MarkReadResult{ConversationID: convID, LastReadMessageID: msgID, TotalUnread: 0}, nil
}

func (f *fakeChatService) SetTyping(_ context.Context, _, _ int64, _ bool) error {
	return nil
}

func (f *fakeChatService) ClearHistory(_ context.Context, _, _ int64) (int64, error) {
	return 0, nil
}

func (f *fakeChatService) SetMuted(_ context.Context, _, _ int64, _ bool) (*time.Time, error) {
	return nil, nil
}

func setupTestRouter(svc ChatService, hub *realtime.Hub) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	v1 := r.Group("/api/v1")
	h := NewChatHandler(svc, nil)
	var sseSvc SSETicketService
	if ts, ok := svc.(SSETicketService); ok {
		sseSvc = ts
	}
	sse := NewSSEHandler(hub, sseSvc, fakeVerifier{}, nil)
	RegisterRoutes(v1, h, sse, fakeVerifier{})
	return r
}

func TestChatHandler_AuthAndREST(t *testing.T) {
	hub := realtime.NewHub()
	r := setupTestRouter(&fakeChatService{}, hub)

	// Unauthenticated 401
	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/conversations", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusUnauthorized, w.Code)

	// Direct conversation 200
	req = httptest.NewRequest(http.MethodPost, "/api/v1/chat/conversations/direct", bytes.NewBufferString(`{"target_user_id":2}`))
	req.Header.Set("Authorization", "Bearer user-1")
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"id":10`)

	// Send message: 201 first, 200 on idempotent replay
	for i, expectedCode := range []int{http.StatusCreated, http.StatusOK} {
		req = httptest.NewRequest(http.MethodPost, "/api/v1/chat/conversations/10/messages", bytes.NewBufferString(`{"client_msg_id":"c1","body":"hello"}`))
		req.Header.Set("Authorization", "Bearer user-1")
		req.Header.Set("Content-Type", "application/json")
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, expectedCode, w.Code, "attempt %d", i)
	}
}

func TestSSEHandler_StreamsReadyAndLiveEvents(t *testing.T) {
	hub := realtime.NewHub()
	r := setupTestRouter(&fakeChatService{}, hub)
	srv := httptest.NewServer(r)
	defer srv.Close()

	// Unauthenticated SSE returns 401
	unauthResp, err := http.Get(srv.URL + "/api/v1/chat/events")
	require.NoError(t, err)
	unauthResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, unauthResp.StatusCode)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/chat/events", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer user-1")

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.True(t, strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream"))
	assert.Equal(t, "no", resp.Header.Get("X-Accel-Buffering"))

	scanner := bufio.NewScanner(resp.Body)
	lines := make(chan string, 32)
	go func() {
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	// Expect initial "event: ready"
	var sawReady bool
	deadline := time.After(2 * time.Second)
	for !sawReady {
		select {
		case line := <-lines:
			if line == "event: ready" {
				sawReady = true
			}
		case <-deadline:
			t.Fatal("timed out waiting for ready event")
		}
	}

	// Publish live event
	hub.PublishLocal([]int64{1}, realtime.Event{
		ID:   "evt-99",
		Type: realtime.EventMessageCreated,
		Data: json.RawMessage(`{"conversation_id":10}`),
	})

	var sawMsgEvent bool
	deadline2 := time.After(2 * time.Second)
	for !sawMsgEvent {
		select {
		case line := <-lines:
			if line == "event: message.created" {
				sawMsgEvent = true
			}
		case <-deadline2:
			t.Fatal("timed out waiting for message.created event")
		}
	}

	// Closing hub terminates stream cleanly
	hub.CloseAll()
	cancel()
}

func TestSSEHandler_TicketAuth(t *testing.T) {
	hub := realtime.NewHub()
	svc := &fakeChatService{
		tickets: map[string]int64{},
	}
	r := setupTestRouter(svc, hub)
	srv := httptest.NewServer(r)
	defer srv.Close()

	// Unauthenticated ticket creation returns 401
	unauthReq, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/chat/events/ticket", nil)
	require.NoError(t, err)
	unauthResp, err := http.DefaultClient.Do(unauthReq)
	require.NoError(t, err)
	unauthResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, unauthResp.StatusCode)

	// Authenticated ticket creation returns 200 + ticket
	ticketReq, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/chat/events/ticket", nil)
	require.NoError(t, err)
	ticketReq.Header.Set("Authorization", "Bearer user-1")
	ticketResp, err := http.DefaultClient.Do(ticketReq)
	require.NoError(t, err)
	defer ticketResp.Body.Close()
	assert.Equal(t, http.StatusOK, ticketResp.StatusCode)

	var envelope struct {
		Status bool `json:"status"`
		Data   struct {
			Ticket    string `json:"ticket"`
			ExpiresIn int    `json:"expires_in"`
		} `json:"data"`
	}
	require.NoError(t, json.NewDecoder(ticketResp.Body).Decode(&envelope))
	require.NotEmpty(t, envelope.Data.Ticket)
	assert.Equal(t, 30, envelope.Data.ExpiresIn)

	// Connect SSE with valid one-time ticket -> 200 + ready event
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/chat/events?ticket="+envelope.Data.Ticket, nil)
	require.NoError(t, err)
	sseResp, err := http.DefaultClient.Do(sseReq)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, sseResp.StatusCode)
	sseResp.Body.Close()

	// Reusing the same ticket must fail with 401
	reuseResp, err := http.Get(srv.URL + "/api/v1/chat/events?ticket=" + envelope.Data.Ticket)
	require.NoError(t, err)
	reuseResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, reuseResp.StatusCode)

	// Unknown / expired ticket must fail with 401
	badResp, err := http.Get(srv.URL + "/api/v1/chat/events?ticket=invalid-ticket")
	require.NoError(t, err)
	badResp.Body.Close()
	assert.Equal(t, http.StatusUnauthorized, badResp.StatusCode)

	hub.CloseAll()
}

func TestChatHandler_SearchUsers(t *testing.T) {
	hub := realtime.NewHub()
	r := setupTestRouter(&fakeChatService{}, hub)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/users?q=lan&limit=10", nil)
	req.Header.Set("Authorization", "Bearer user-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"items"`)
	assert.Contains(t, w.Body.String(), `"Lan Chi"`)
}

func TestChatHandler_ListConversations_UnreadOnlyParam(t *testing.T) {
	hub := realtime.NewHub()
	svc := &fakeChatService{}
	r := setupTestRouter(svc, hub)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/conversations?q=lan&unread_only=true&limit=15", nil)
	req.Header.Set("Authorization", "Bearer user-1")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, "lan", svc.lastList.Query)
	assert.True(t, svc.lastList.UnreadOnly)
	assert.Equal(t, int32(15), svc.lastList.Limit)
}

func TestChatHandler_ReactMessage(t *testing.T) {
	hub := realtime.NewHub()
	svc := &fakeChatService{}
	r := setupTestRouter(svc, hub)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/chat/conversations/10/messages/55/reaction", bytes.NewBufferString(`{"emoji":"❤️"}`))
	req.Header.Set("Authorization", "Bearer user-1")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, int64(10), svc.lastReact.convID)
	assert.Equal(t, int64(55), svc.lastReact.msgID)
	assert.Equal(t, "❤️", svc.lastReact.emoji)
	assert.Contains(t, w.Body.String(), `"message_id":55`)
}
