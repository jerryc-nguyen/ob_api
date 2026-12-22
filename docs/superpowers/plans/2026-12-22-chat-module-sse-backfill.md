# Go Chat Module, SSE Realtime & Rails Backfill Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the `internal/modules/chat` Go module (DM 1-on-1 MVP on a Group/Book Club-ready schema), extend `internal/backfill` to preserve legacy Rails 1-on-1 chat history with original IDs, and deliver realtime updates via SSE + PostgreSQL `LISTEN/NOTIFY` + REST cursor catch-up.

**Architecture:** Modular monolith following `ob_v2/api` conventions (`migrations/00009_create_chat_tables.sql`, `internal/modules/chat/{module.go,store,service,realtime,handler}`). Writes go through REST (`POST`/`DELETE`) inside Postgres transactions and publish compact envelopes via `pg_notify('chat_events', ...)`. A dedicated `PGListener` goroutine fans events out to an in-memory per-user `Hub`, which streams SSE frames on `GET /api/v1/chat/events` with `http.ResponseController.SetWriteDeadline(time.Time{})` and 25s heartbeats.

**Tech Stack:** Go 1.27, Gin, pgx/v5, PostgreSQL (`LISTEN/NOTIFY`), Goose migrations, `sqlc` query/store layout, `testify`. Zero new external Go dependencies and zero Redis.

**Spec:** `/Users/nhan/learning/ob_v2/api/docs/superpowers/specs/2026-12-22-chat-module-sse-backfill-design.md`

## Global Constraints

- Zero new external Go packages in `go.mod` and zero Redis dependency.
- All REST endpoints use `middleware.RequireAuth` and `httpkit.Response[T]` (`{ status, code, data, message }`).
- Preserve original Rails `chat_rooms.id` and `chats.id` during backfill via `OVERRIDING SYSTEM VALUE` and update identity sequences afterward.
- `direct_key` (`"<min>:<max>"`) is strictly `NOT NULL` + `UNIQUE` for `kind = 'direct'` and `NULL` for `group` / `book_club`.
- SSE handler MUST clear write deadline (`http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{})`), set `X-Accel-Buffering: no`, send `: ping\n\n` heartbeats every 25s, and exit cleanly on request/shutdown context cancellation.
- Never stage or commit unrelated pre-existing modified files in `ob_v2`.

## Review Focus

1. **Legacy duplicate DM rooms during backfill**: Rails had no unique constraint on `participant_ids`, so two `chat_rooms` can have the same pair of users -> `chat_mapper` / `runner` must deterministically merge duplicates into one canonical `conversation_id` and remap their `chat_room_users` and `chats` instead of failing on `direct_key` uniqueness.
2. **Unread count when `last_read_message_id = 0` or `deleted_at IS NOT NULL`**: Newly joined rooms (`last_read_message_id = 0`) must count all non-deleted messages from other users; deleted messages must never inflate unread count; own messages must never count as unread.
3. **Send idempotency under network retry**: Sending twice with the same `(conversation_id, sender_id, client_msg_id)` must return the existing message (`200 OK`) without inserting a duplicate row or double-notifying.
4. **PostgreSQL `NOTIFY` 8KB payload limit**: Messages longer than ~7000 bytes serialized must emit a compact truncated envelope (`{ conversation_id, message_id, truncated: true }`) rather than failing `pg_notify`.
5. **Slow/dead SSE clients & graceful shutdown**: A hung SSE client must never block `Hub.Publish` for other users (non-blocking channel send), and cancelling the app shutdown context must terminate active SSE handlers before `http.Server.Shutdown` times out.

---

### Task 1: Schema Migration, Store Layer & Rails Chat Backfill

**Files:**
- Create: `/Users/nhan/learning/ob_v2/api/migrations/00009_create_chat_tables.sql`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/queries/conversations.sql`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/queries/messages.sql`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/gen/models.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/gen/querier.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/gen/db.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/gen/conversations.sql.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/store/gen/messages.sql.go`
- Modify: `/Users/nhan/learning/ob_v2/api/sqlc.yaml`
- Create: `/Users/nhan/learning/ob_v2/api/internal/backfill/chat_mapper.go`
- Modify: `/Users/nhan/learning/ob_v2/api/internal/backfill/runner.go`
- Test: `/Users/nhan/learning/ob_v2/api/internal/backfill/chat_mapper_test.go`

**Interfaces:**
- Consumes: `migrations/00002_create_users_and_oauth_accounts.sql`, `migrations/00003_create_books_tables.sql`, `internal/backfill/runner.go`
- Produces:
  - `DirectKey(userA, userB int64) string`
  - `MapLegacyChatRoom(...)`, `MapLegacyChatMemberStatus(int) string`, `MapLegacyMessageKind(int) string`, `BuildLegacyMessageMeta(raw []byte, chatType int) []byte`
  - `gen.Querier` interface & `gen.New(db gen.DBTX) *gen.Queries` for `conversations`, `conversation_members`, `messages`

- [ ] **Step 1: Write failing tests in `internal/backfill/chat_mapper_test.go`**

Test:
1. `CanonicalDirectKey(10, 3) == "3:10"` and `CanonicalDirectKey(3, 10) == "3:10"`.
2. `PlanLegacyChatRoomMigration` deduplicates two legacy rooms sharing `[10, 3]` into one canonical room ID and records `roomRemap[duplicateID] = canonicalID`, maps 3+ participants to `kind = "group"` with `direct_key = nil`, and skips rooms with `< 2` valid users.
3. `MapLegacyMessageKind` maps `0 -> "text"`, `1 -> "image"`, `2 -> "sticker"`, unknown -> `"text"`.
4. `BuildLegacyMessageMeta` preserves image JSON fields and injects `"legacy_chat_type": "swap_session"` when `chatType == 1`.

- [ ] **Step 2: Run Go tests to verify failure**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/backfill/...`
Expected: FAIL (undefined mapper functions).

- [ ] **Step 3: Create migration `00009_create_chat_tables.sql`, `sqlc.yaml` entry, `chat/store/{queries,gen}`, `chat_mapper.go`, and wire `migrateChatRooms` / `migrateChatRoomUsers` / `migrateChats` / `reconcileChatMetadata` + `syncSequences` in `runner.go`**

- [ ] **Step 4: Run Go tests and vet to verify pass**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/backfill/... && go vet ./internal/modules/chat/store/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/nhan/learning/ob_v2 add api/migrations/00009_create_chat_tables.sql api/sqlc.yaml api/internal/modules/chat/store api/internal/backfill/chat_mapper.go api/internal/backfill/chat_mapper_test.go api/internal/backfill/runner.go
git -C /Users/nhan/learning/ob_v2 commit -m "feat(chat): add chat schema migration, store layer, and Rails history backfill"
```

---

### Task 2: Realtime SSE Hub & PostgreSQL `LISTEN/NOTIFY` Broker

**Files:**
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/realtime/events.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/realtime/hub.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/realtime/pg_listener.go`
- Test: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/realtime/hub_test.go`

**Interfaces:**
- Consumes: `pgx/v5/pgxpool`
- Produces:
  - `Event` (`ID`, `Type`, `Data json.RawMessage`), `NotifyEnvelope` (`RecipientUserIDs []int64`, `Event Event`)
  - `EncodeNotifyPayload(recipientIDs []int64, ev Event, fallbackTruncated Event) (string, error)` (enforces `<= 7000` bytes safety cap)
  - `Hub`: `NewHub() *Hub`, `Subscribe(userID int64) (clientID string, ch <-chan Event, unsubscribe func())`, `PublishLocal(recipientIDs []int64, ev Event)`, `CloseAll()`, `ShutdownCh() <-chan struct{}`
  - `PGListener`: `NewPGListener(pool *pgxpool.Pool, hub *Hub, log *slog.Logger) *PGListener`, `Start(ctx context.Context)`, `Notify(ctx context.Context, db gen.DBTX, recipientIDs []int64, ev Event, fallback Event) error`

- [ ] **Step 1: Write failing tests in `internal/modules/chat/realtime/hub_test.go`**

Test:
1. Multi-device fan-out: subscribing 2 clients for user 1 and 1 client for user 2 delivers `PublishLocal([]int64{1}, ev)` to both clients of user 1 and not user 2.
2. Unsubscribe removes client cleanly and stops delivery without panic.
3. Slow consumer (unbuffered/full channel after 64 events) never blocks `PublishLocal` for other recipients.
4. `EncodeNotifyPayload` returns truncated fallback payload when `ev.Data` exceeds 7000 bytes.
5. `CloseAll()` closes `ShutdownCh()` so SSE handlers exit cleanly.

- [ ] **Step 2: Run Go tests to verify failure**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/modules/chat/realtime/...`
Expected: FAIL.

- [ ] **Step 3: Implement `events.go`, `hub.go`, and `pg_listener.go`**

- [ ] **Step 4: Run Go tests to verify pass**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/modules/chat/realtime/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/nhan/learning/ob_v2 add api/internal/modules/chat/realtime
git -C /Users/nhan/learning/ob_v2 commit -m "feat(chat): add SSE hub and Postgres LISTEN/NOTIFY broker"
```

---

### Task 3: Chat Domain Service (Conversations, Messages, Unread, Idempotency & Typing)

**Files:**
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/service/service.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/service/conversations.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/service/messages.go`
- Test: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/service/service_test.go`

**Interfaces:**
- Consumes: Task 1 (`gen.Querier`, `DirectKey`), Task 2 (`realtime.Event`, `Publisher` interface), `contracts.UserReader`, `db.TxManager`, `sanitizer.Sanitizer`, `apperr`
- Produces:
  - `Service` methods:
    - `ListConversations(ctx, actorID, ListConversationsInput) (ListConversationsResult, error)`
    - `GetOrCreateDirect(ctx, actorID, targetUserID int64) (ConversationView, error)`
    - `ListMessages(ctx, actorID, conversationID int64, ListMessagesInput) (ListMessagesResult, error)`
    - `SendMessage(ctx, actorID, conversationID int64, SendMessageInput) (SendMessageResult, error)` (returns `Created: bool` for 201 vs 200 idempotent replay)
    - `DeleteMessage(ctx, actorID, conversationID, messageID int64) (MessageView, error)`
    - `MarkRead(ctx, actorID, conversationID, lastReadMessageID int64) (MarkReadResult, error)`
    - `SetTyping(ctx, actorID, conversationID int64, isTyping bool) error`
    - `ClearHistory(ctx, actorID, conversationID int64) (int64, error)`
    - `SetMuted(ctx, actorID, conversationID int64, muted bool) (*time.Time, error)`

- [ ] **Step 1: Write failing tests in `internal/modules/chat/service/service_test.go`**

Using fake `gen.Querier`, `TxManager`, `UserReader`, and `Publisher`, test:
1. `GetOrCreateDirect` rejects self-DM (`actorID == targetUserID`) with `apperr.KindBadRequest`, rejects missing target user with `apperr.KindNotFound`, and creates/returns canonical `direct_key = "1:2"`.
2. `SendMessage` trims/sanitizes body, rejects empty or `> 4000` runes with `KindValidation`, rejects non-member with `KindForbidden`, rejects cross-conversation `reply_to_message_id` with `KindBadRequest`, inserts and emits `message.created` event, and on duplicate `client_msg_id` returns existing message with `Created = false` without re-emitting.
3. `DeleteMessage` allows sender to tombstone own message and emits `message.deleted`, while returning `KindForbidden` when another member tries to delete it.
4. `MarkRead` advances `last_read_message_id` monotonically (`GREATEST`) and emits `conversation.read`.
5. `ListMessages` supports `after_id` catch-up mode and enforces membership.

- [ ] **Step 2: Run Go tests to verify failure**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/modules/chat/service/...`
Expected: FAIL.

- [ ] **Step 3: Implement `service.go`, `conversations.go`, and `messages.go`**

- [ ] **Step 4: Run Go tests to verify pass**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/modules/chat/service/...`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git -C /Users/nhan/learning/ob_v2 add api/internal/modules/chat/service
git -C /Users/nhan/learning/ob_v2 commit -m "feat(chat): implement chat domain service with idempotency and SSE publishing"
```

---

### Task 4: REST & SSE Handlers, Module Wiring & Graceful Shutdown

**Files:**
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/handler/dto.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/handler/chat_handler.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/handler/sse_handler.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/handler/routes.go`
- Create: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/module.go`
- Modify: `/Users/nhan/learning/ob_v2/api/internal/app/api.go`
- Modify: `/Users/nhan/learning/ob_v2/api/cmd/api/main.go`
- Test: `/Users/nhan/learning/ob_v2/api/internal/modules/chat/handler/chat_handler_test.go`

**Interfaces:**
- Consumes: Task 2 (`realtime.Hub`, `realtime.PGListener`), Task 3 (`service.Service`), `middleware.RequireAuth`, `httpkit`
- Produces:
  - `chat.New(chat.Deps) *chat.Module`, `RegisterRoutes(v1, verifier)`, `Start(ctx)`, `Close()`
  - Full `/api/v1/chat/*` REST + `/api/v1/chat/events` SSE endpoints wired into `app.NewRouterWithDevLog` and shutdown cleanly in `cmd/api/main.go`.

- [ ] **Step 1: Write failing tests in `internal/modules/chat/handler/chat_handler_test.go`**

Test:
1. Unauthenticated requests to `/api/v1/chat/conversations` and `/api/v1/chat/events` return `401`.
2. `POST /api/v1/chat/conversations/direct` returns `200` with `httpkit` envelope `{ status: true, data: { conversation } }`.
3. `POST /api/v1/chat/conversations/10/messages` returns `201` on new message and `200` on idempotent duplicate `client_msg_id`.
4. `GET /api/v1/chat/events` sets `Content-Type: text/event-stream` and `X-Accel-Buffering: no`, immediately streams `event: ready`, streams a live `event: message.created` pushed to `Hub`, and returns cleanly when request context or `Hub.CloseAll()` cancels.

- [ ] **Step 2: Run Go tests to verify failure**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./internal/modules/chat/handler/...`
Expected: FAIL.

- [ ] **Step 3: Implement `dto.go`, `chat_handler.go`, `sse_handler.go`, `routes.go`, `module.go`, and wire `internal/app/api.go` + `cmd/api/main.go`**

Note: Preserve `app.NewRouter` / `app.NewRouterWithDevLog` signature compatibility for existing tests (`api_integration_test.go`); provide `NewRouterWithChatLifecycle` or a `Close` cleanup hook if needed so existing tests compile unchanged.

- [ ] **Step 4: Run full Go test suite & build**

Run: `export PATH="/opt/homebrew/bin:$PATH" && cd /Users/nhan/learning/ob_v2/api && go test -race -count=1 ./... && go build ./cmd/api ./cmd/backfill`
Expected: All packages PASS and binaries compile cleanly.

- [ ] **Step 5: Commit**

```bash
git -C /Users/nhan/learning/ob_v2 add api/internal/modules/chat/handler api/internal/modules/chat/module.go api/internal/app/api.go api/cmd/api/main.go
git -C /Users/nhan/learning/ob_v2 commit -m "feat(chat): wire REST and SSE handlers with graceful shutdown"
```
