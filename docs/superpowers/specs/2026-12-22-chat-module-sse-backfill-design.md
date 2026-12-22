# Chat Module, SSE Realtime & Rails History Backfill Design

**Date:** 2026-12-22
**Repository:** `ob_v2/api`
**Companion Mobile Spec:** `/Users/nhan/learning/ob_mobile/docs/superpowers/specs/2026-12-22-subproject-4-realtime-chat-messages-design.md`

---

## 1. Goals & Scope

Build a production-ready `chat` module inside the `ob_v2/api` modular monolith that:
1. Launches **1-on-1 Direct Messages (DM)** between readers now while using a unified schema ready for **Group Chat** and **Book Club** rooms without breaking migrations.
2. Preserves **100% of legacy 1-on-1 chat history** (`chat_rooms`, `chat_room_users`, `chats`) from the Rails PostgreSQL database via `internal/backfill`, keeping original `id` values.
3. Fixes legacy Rails bugs: DM duplicate race conditions, broken/SQL-injectable unread counting, `NULL` timestamp read bugs, missing idempotency (`client_msg_id`), and HTML-fragment API responses.
4. Delivers realtime updates using **Server-Sent Events (SSE) + PostgreSQL `LISTEN/NOTIFY` + REST cursor catch-up** — requiring **zero new external infrastructure** (no Redis) and **zero new Go dependencies**.

### In Scope (Phase 1)
- DM 1-on-1 creation (`find-or-create` idempotent via DB unique `direct_key`)
- Conversation list with search, unread count per room, total unread badge count, mute & clear history
- Message timeline with `before_id` (older history) and `after_id` (reconnect catch-up)
- Text messages, Reply (`reply_to_message_id`), Delete/Unsend (tombstone), Seen receipt (`last_read_message_id`), ephemeral Typing indicator, and rendering legacy image attachments stored in `messages.meta`
- Single shared SSE stream per user (`/api/v1/chat/events`) with heartbeat and cross-instance Postgres `LISTEN/NOTIFY`
- Backfill pipeline extension in `internal/backfill`

### Out of Scope (Deferred)
- New media/image upload endpoint for chat messages
- Group Chat / Book Club creation, member invite/kick, and join-link endpoints (schema columns are included now; endpoints are Phase 2)
- Push notifications / email reminders via River jobs (can subscribe to service hooks later)

---

## 2. Database Schema (`migrations/00009_create_chat_tables.sql`)

```sql
-- +goose Up
CREATE TABLE conversations (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    kind TEXT NOT NULL DEFAULT 'direct' CHECK (kind IN ('direct', 'group', 'book_club')),
    direct_key TEXT UNIQUE,
    title TEXT NOT NULL DEFAULT '',
    avatar_url TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    book_id BIGINT REFERENCES books(id) ON DELETE SET NULL,
    join_code TEXT UNIQUE,
    creator_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    last_message_id BIGINT,
    last_message_preview TEXT NOT NULL DEFAULT '',
    last_message_at TIMESTAMPTZ,
    members_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_conversations_direct_key CHECK (
        (kind = 'direct' AND direct_key IS NOT NULL) OR
        (kind <> 'direct' AND direct_key IS NULL)
    )
);

CREATE INDEX idx_conversations_last_message_at ON conversations (last_message_at DESC NULLS LAST, id DESC);
CREATE INDEX idx_conversations_book_id ON conversations (book_id) WHERE book_id IS NOT NULL;

CREATE TABLE conversation_members (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'admin', 'member')),
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'left', 'removed')),
    last_read_message_id BIGINT NOT NULL DEFAULT 0,
    last_read_at TIMESTAMPTZ,
    cleared_before_message_id BIGINT NOT NULL DEFAULT 0,
    muted_until TIMESTAMPTZ,
    joined_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    left_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_conversation_members_conv_user UNIQUE (conversation_id, user_id)
);

CREATE INDEX idx_conversation_members_user_active ON conversation_members (user_id, status);
CREATE INDEX idx_conversation_members_conv_active ON conversation_members (conversation_id, status);

CREATE TABLE messages (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    sender_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    kind TEXT NOT NULL DEFAULT 'text' CHECK (kind IN ('text', 'image', 'sticker', 'book_share', 'system')),
    body TEXT NOT NULL DEFAULT '',
    reply_to_message_id BIGINT REFERENCES messages(id) ON DELETE SET NULL,
    meta JSONB NOT NULL DEFAULT '{}'::jsonb,
    client_msg_id TEXT,
    deleted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_messages_conversation_id_desc ON messages (conversation_id, id DESC);
CREATE UNIQUE INDEX uq_messages_idempotency
    ON messages (conversation_id, sender_id, client_msg_id)
    WHERE client_msg_id IS NOT NULL AND sender_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversation_members;
DROP TABLE IF EXISTS conversations;
```

### Schema Invariants
- **`direct_key`**: Canonical string `fmt.Sprintf("%d:%d", min(a, b), max(a, b))`. Enforced by `UNIQUE` and `chk_conversations_direct_key`, eliminating duplicate DM creation under concurrency while allowing unlimited `group` / `book_club` conversations with overlapping members (`direct_key IS NULL`).
- **Unread calculation (bug-free)**: For an active member `(conversation_id, user_id)`, unread count in a room is:
  ```sql
  SELECT COUNT(*) FROM messages m
  WHERE m.conversation_id = cm.conversation_id
    AND m.id > GREATEST(cm.last_read_message_id, cm.cleared_before_message_id)
    AND m.sender_id IS DISTINCT FROM cm.user_id
    AND m.deleted_at IS NULL
  ```
  `total_unread_conversations` counts distinct active conversations where at least one such message exists (and `muted_until IS NULL OR muted_until <= now()` is optionally excluded or flagged; unread badge counts non-muted conversations with unread messages).
- **Clear history**: Sets `cleared_before_message_id = COALESCE(conversations.last_message_id, 0)` and `last_read_message_id = GREATEST(last_read_message_id, COALESCE(conversations.last_message_id, 0))` for that member only.
- **Delete/Unsend**: Only the message sender can delete their own non-deleted message. Sets `deleted_at = now()`, `body = ''`, `meta = '{}'::jsonb` (tombstone preserved so replies referencing `reply_to_message_id` render cleanly as deleted).

---

## 3. Rails History Backfill (`internal/backfill`)

Extend `Runner.Run(ctx)` after `migrateUsers`, `migrateBooks`, and `migrateVotes`, before `syncSequences`:

1. **`migrateChatRooms(ctx, validUserIDs)`**:
   - Read legacy `chat_rooms` (`id, participant_ids, creator_id, last_message, real_updated_at, created_at, updated_at`).
   - Filter valid participant IDs against `validUserIDs`; deduplicate & sort ascending.
   - If `len(participants) == 2`: `kind = 'direct'`, `direct_key = "min:max"`. If `direct_key` already exists from legacy duplicate rooms, record an ID remap (`oldRoomID -> canonicalRoomID`) so legacy messages/members merge cleanly into the canonical room instead of failing the unique constraint.
   - If `len(participants) > 2`: `kind = 'group'`, `direct_key = NULL`.
   - If `len(participants) < 2`: skip orphan empty room and log warning.
   - Insert into `conversations` with `OVERRIDING SYSTEM VALUE` preserving `id`.
2. **`migrateChatRoomUsers(ctx, validUserIDs, roomRemap)`**:
   - Read `chat_room_users` (`chat_room_id, user_id, status, read_chats_at, deleted_chats_at, created_at, updated_at`).
   - Map `status`: `0 -> 'active'`, `1 -> 'left'`.
   - Map `role`: `'owner'` if `user_id == creator_id`, else `'member'`.
   - Insert with `ON CONFLICT (conversation_id, user_id) DO UPDATE` (prefer `'active'`, max timestamps).
3. **`migrateChats(ctx, validUserIDs, roomRemap)`**:
   - Read `chats` (`id, chat_room_id, sender_id, message, chat_type, content_type, meta, created_at, updated_at`).
   - Map `content_type`: `0 -> 'text'`, `1 -> 'image'`, `2 -> 'sticker'`.
   - Preserve `meta` JSONB (inject `legacy_chat_type` if `chat_type == 1` (`swap_session`)).
   - Insert into `messages` with `OVERRIDING SYSTEM VALUE` preserving `id`.
4. **`reconcileChatMetadata(ctx)`**:
   - Update `conversations.last_message_id`, `last_message_preview`, `last_message_at`, `members_count` from actual migrated `messages` and `conversation_members`.
   - Convert legacy `read_chats_at` -> `last_read_message_id` (`MAX(m.id)` where `m.created_at <= read_chats_at`) and `deleted_chats_at` -> `cleared_before_message_id`.
5. **`syncSequences(ctx)`**:
   - Add `'conversations'`, `'conversation_members'`, `'messages'` to sequence sync list.

Pure mapping functions live in `internal/backfill/chat_mapper.go` with unit tests in `chat_mapper_test.go`.

---

## 4. Module Architecture (`internal/modules/chat`)

Follow existing module layout:
```
internal/modules/chat/
├── module.go                    # New(Deps), RegisterRoutes(v1, verifier), Start(ctx) / Stop()
├── handler/
│   ├── routes.go                # Registers /chat/* with middleware.RequireAuth
│   ├── chat_handler.go          # REST endpoints
│   ├── sse_handler.go           # GET /chat/events SSE endpoint
│   ├── dto.go                   # Request/Response JSON structs
│   └── chat_handler_test.go
├── service/
│   ├── service.go               # Core chat domain service
│   ├── conversations.go         # Direct create, list, unread count, read, clear, mute
│   ├── messages.go              # List (before/after), send (idempotent), delete, typing
│   └── service_test.go
├── realtime/
│   ├── hub.go                   # In-memory per-user multi-device fan-out hub
│   ├── pg_listener.go           # Dedicated pgx connection LISTEN 'chat_events' + auto-reconnect
│   ├── events.go                # Event types & JSON envelope
│   └── hub_test.go
└── store/
    ├── queries/
    │   ├── conversations.sql
    │   └── messages.sql
    └── gen/                     # Generated by sqlc (add entry to sqlc.yaml)
```

Dependencies injected via `chat.Deps`:
- `Pool *pgxpool.Pool`
- `TxManager *db.TxManager`
- `UserReader contracts.UserReader`
- `Sanitizer *sanitizer.Sanitizer`
- `Logger *slog.Logger`

---

## 5. REST API Contract (`/api/v1/chat`)

All REST endpoints require `Authorization: Bearer <jwt>` (`middleware.RequireAuth`) and return standard `httpkit.Response[T]` (`{ status, code, data, message }`).

| Method | Path | Query / Body | Response `data` |
|---|---|---|---|
| `GET` | `/api/v1/chat/conversations` | `?q=&limit=20&before_id=` | `{ items: ConversationDTO[], next_before_id: int64\|null, total_unread: int }` |
| `POST` | `/api/v1/chat/conversations/direct` | `{ target_user_id: int64 }` | `{ conversation: ConversationDTO }` (rejects self-DM with `400`, unknown user with `404`) |
| `GET` | `/api/v1/chat/conversations/:id/messages` | `?before_id=&after_id=&limit=30` | `{ items: MessageDTO[], has_more: bool, peer_last_read_message_id: int64 }` |
| `POST` | `/api/v1/chat/conversations/:id/messages` | `{ client_msg_id: string, body: string, reply_to_message_id?: int64 }` | `{ message: MessageDTO }` (`201 Created`; returns existing message with `200 OK` if duplicate `client_msg_id`) |
| `DELETE` | `/api/v1/chat/conversations/:id/messages/:messageId` | — | `{ message: MessageDTO }` (tombstone; `403` if not sender) |
| `POST` | `/api/v1/chat/conversations/:id/read` | `{ last_read_message_id: int64 }` | `{ conversation_id: int64, last_read_message_id: int64, total_unread: int }` |
| `POST` | `/api/v1/chat/conversations/:id/typing` | `{ is_typing: bool }` | `{ ok: true }` (ephemeral; does not write DB) |
| `POST` | `/api/v1/chat/conversations/:id/clear` | — | `{ conversation_id: int64, cleared_before_message_id: int64 }` |
| `POST` | `/api/v1/chat/conversations/:id/mute` | `{ muted: bool }` | `{ conversation_id: int64, muted_until: string\|null }` |
| `GET` | `/api/v1/chat/events` | Header `Authorization: Bearer ...`, optional `Last-Event-ID` | `text/event-stream` |

### Key DTO Shapes
- **`ConversationDTO`**:
  `id`, `kind`, `title`, `avatar_url`, `peer` (`{ id, name, slug, avatar_url } | null` for direct), `last_message_id`, `last_message_preview`, `last_message_at`, `unread_count`, `muted`, `peer_last_read_message_id`, `members_count`.
- **`MessageDTO`**:
  `id`, `conversation_id`, `sender_id`, `sender` (`{ id, name, slug, avatar_url } | null`), `kind`, `body`, `reply_to` (`{ id, sender_name, body, deleted } | null`), `meta` (`Record<string, any>` — includes legacy image URL if `kind == 'image'`), `client_msg_id`, `deleted` (`bool`), `created_at`.

---

## 6. SSE Realtime Design (`GET /api/v1/chat/events`)

### Protocol & Headers
- `Content-Type: text/event-stream`
- `Cache-Control: no-cache, no-transform`
- `Connection: keep-alive`
- `X-Accel-Buffering: no`
- **Write Deadline Override**: Call `http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{})` so `http.Server.WriteTimeout` (`30s`) does not kill active SSE streams.
- **Heartbeat**: Send `: ping\n\n` every `25s` and flush.
- **Initial Handshake**: Immediately emit `event: ready\ndata: {"server_time":"..."}\n\n` so clients know the stream is live and can trigger catch-up if reconnecting.

### Event Types
Every event uses SSE framing:
```
id: <event_id>
event: <event_type>
data: <json_payload>

```
1. `message.created`: `{ conversation_id, message: MessageDTO }`
2. `message.deleted`: `{ conversation_id, message_id, deleted_at }`
3. `conversation.read`: `{ conversation_id, user_id, last_read_message_id, read_at }`
4. `typing`: `{ conversation_id, user_id, is_typing }`

### Cross-Instance Fan-Out (`LISTEN/NOTIFY`)
- Service publishes via `SELECT pg_notify('chat_events', $1)` with envelope `{ recipient_user_ids: []int64, event: Event }`.
- **8KB payload safety**: PostgreSQL `NOTIFY` caps payloads at 8000 bytes. If serialized payload exceeds 7000 bytes (e.g., long message body), send a lightweight envelope `{ conversation_id, message_id, truncated: true }` so clients fetch via `GET /conversations/:id/messages?after_id=...`.
- `PGListener` maintains a dedicated `pgxpool` connection listening on `chat_events`, reconnecting with exponential backoff (1s..15s) on disconnect.
- `Hub` uses buffered channels (`cap = 64`) per client connection; if a slow client's buffer is full, drop the event and send a `resync` signal or close the stream cleanly so the client reconnects and runs cursor catch-up.

---

## 7. Security, Error Handling & Testing

- **Authorization**: Every conversation endpoint verifies the authenticated `actor.UserID` is an `active` member of `conversation_id` (returns `403 Forbidden` or `404 Not Found`).
- **Validation**: Trim message body; require `1 <= rune_count <= 4000` for `kind='text'`; sanitize HTML via existing `sanitizer.Sanitizer`; validate `reply_to_message_id` belongs to the same `conversation_id`.
- **Rate / Abuse Guards**: Reject empty `client_msg_id` on send (or generate fallback UUID if omitted, while encouraging client-provided UUID); typing endpoint enforces per-user cooldown / fire-and-forget.
- **Graceful Shutdown**: `cmd/api/main.go` cancels the SSE hub context on SIGINT/SIGTERM so all active SSE handlers exit cleanly before `http.Server.Shutdown` completes.
- **Test Coverage**:
  - `chat_mapper_test.go`: legacy Rails room/member/message mapping + duplicate DM room merge.
  - `service_test.go`: DM creation idempotency, self-DM rejection, non-member forbidden, send idempotency via `client_msg_id`, unread count with `last_read_message_id = 0`, clear history isolation, delete tombstone sender-only check.
  - `hub_test.go`: multi-device fan-out, unsubscribe cleanup, slow-consumer non-blocking behavior.
  - `chat_handler_test.go`: REST status codes/envelopes + `httptest` SSE stream receiving live events and terminating cleanly on context cancel.
