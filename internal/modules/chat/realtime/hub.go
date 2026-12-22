package realtime

import (
	"strconv"
	"sync"
	"sync/atomic"
)

const clientBufferSize = 64

type clientTarget struct {
	userID   int64
	clientID string
	ch       chan Event
}

type Hub struct {
	mu         sync.RWMutex
	clients    map[int64]map[string]chan Event
	nextID     atomic.Uint64
	shutdownCh chan struct{}
	closeOnce  sync.Once
}

func NewHub() *Hub {
	return &Hub{
		clients:    make(map[int64]map[string]chan Event),
		shutdownCh: make(chan struct{}),
	}
}

func (h *Hub) Subscribe(userID int64) (string, <-chan Event, func()) {
	clientID := strconv.FormatUint(h.nextID.Add(1), 10)
	ch := make(chan Event, clientBufferSize)

	h.mu.Lock()
	if _, ok := h.clients[userID]; !ok {
		h.clients[userID] = make(map[string]chan Event)
	}
	h.clients[userID][clientID] = ch
	h.mu.Unlock()

	unsub := func() {
		h.removeClient(userID, clientID)
	}

	return clientID, ch, unsub
}

func (h *Hub) removeClient(userID int64, clientID string) {
	h.mu.Lock()
	if userClients, ok := h.clients[userID]; ok {
		if ch, exists := userClients[clientID]; exists {
			delete(userClients, clientID)
			close(ch)
			if len(userClients) == 0 {
				delete(h.clients, userID)
			}
		}
	}
	h.mu.Unlock()
}

func (h *Hub) PublishLocal(recipientIDs []int64, ev Event) {
	h.mu.RLock()
	targets := make([]clientTarget, 0, len(recipientIDs))
	for _, uid := range recipientIDs {
		for cid, ch := range h.clients[uid] {
			targets = append(targets, clientTarget{userID: uid, clientID: cid, ch: ch})
		}
	}
	h.mu.RUnlock()

	for _, t := range targets {
		func(target clientTarget) {
			h.mu.Lock()
			userClients := h.clients[target.userID]
			ch, exists := userClients[target.clientID]
			if !exists {
				h.mu.Unlock()
				return
			}
			select {
			case ch <- ev:
				h.mu.Unlock()
			default:
				// Slow consumer: evict & close channel so client reconnects + catches up via after_id.
				delete(userClients, target.clientID)
				if len(userClients) == 0 {
					delete(h.clients, target.userID)
				}
				close(ch)
				h.mu.Unlock()
			}
		}(t)
	}
}

func (h *Hub) CloseAll() {
	h.closeOnce.Do(func() {
		close(h.shutdownCh)
	})
}

func (h *Hub) ShutdownCh() <-chan struct{} {
	return h.shutdownCh
}
