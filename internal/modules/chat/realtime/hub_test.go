package realtime

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHub_MultiDeviceFanOutAndUnsubscribe(t *testing.T) {
	hub := NewHub()
	_, ch1a, unsub1a := hub.Subscribe(1)
	_, ch1b, unsub1b := hub.Subscribe(1)
	_, ch2, unsub2 := hub.Subscribe(2)
	defer unsub1b()
	defer unsub2()

	ev := Event{
		ID:   "evt-1",
		Type: EventMessageCreated,
		Data: json.RawMessage(`{"conversation_id":10}`),
	}
	hub.PublishLocal([]int64{1}, ev)

	select {
	case got := <-ch1a:
		assert.Equal(t, "evt-1", got.ID)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for ch1a")
	}

	select {
	case got := <-ch1b:
		assert.Equal(t, "evt-1", got.ID)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for ch1b")
	}

	select {
	case got := <-ch2:
		t.Fatalf("unexpected event for user 2: %+v", got)
	case <-time.After(30 * time.Millisecond):
	}

	unsub1a()
	hub.PublishLocal([]int64{1}, Event{ID: "evt-2", Type: EventTyping, Data: json.RawMessage(`{}`)})

	select {
	case got := <-ch1b:
		assert.Equal(t, "evt-2", got.ID)
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for ch1b after unsub1a")
	}
}

func TestHub_SlowConsumerDoesNotBlock(t *testing.T) {
	hub := NewHub()
	_, slowCh, unsubSlow := hub.Subscribe(1)
	_, fastCh, unsubFast := hub.Subscribe(2)
	defer unsubSlow()
	defer unsubFast()

	// Fill slow consumer buffer (64) + 1 more -> slow channel closes without blocking
	for i := 0; i < 80; i++ {
		hub.PublishLocal([]int64{1}, Event{ID: "flood", Type: EventTyping, Data: json.RawMessage(`{}`)})
	}
	_, open := <-slowCh
	for open {
		_, open = <-slowCh
	}
	assert.False(t, open)

	// Fast consumer on user 2 still receives immediately
	hub.PublishLocal([]int64{2}, Event{ID: "fast-evt", Type: EventMessageCreated, Data: json.RawMessage(`{}`)})
	select {
	case got := <-fastCh:
		assert.Equal(t, "fast-evt", got.ID)
	case <-time.After(time.Second):
		t.Fatal("slow consumer blocked fast consumer")
	}
}

func TestEncodeNotifyPayload_TruncatesOversizedEvent(t *testing.T) {
	huge := `{"body":"` + strings.Repeat("a", 8000) + `"}`
	ev := Event{ID: "1", Type: EventMessageCreated, Data: json.RawMessage(huge)}
	fallback := Event{ID: "1", Type: EventMessageCreated, Data: json.RawMessage(`{"conversation_id":10,"message_id":99,"truncated":true}`)}

	payload, err := EncodeNotifyPayload([]int64{1, 2}, ev, fallback)
	require.NoError(t, err)
	assert.LessOrEqual(t, len(payload), maxNotifyPayloadBytes)

	var env NotifyEnvelope
	require.NoError(t, json.Unmarshal([]byte(payload), &env))
	assert.Contains(t, string(env.Event.Data), `"truncated":true`)
}

func TestHub_CloseAllClosesShutdownChannel(t *testing.T) {
	hub := NewHub()
	hub.CloseAll()

	select {
	case <-hub.ShutdownCh():
	case <-time.After(time.Second):
		t.Fatal("ShutdownCh was not closed by CloseAll")
	}
}
