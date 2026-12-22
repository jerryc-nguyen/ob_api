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
