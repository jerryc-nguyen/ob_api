-- +goose Up
CREATE TABLE chat_sse_tickets (
    ticket TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_chat_sse_tickets_expires_at ON chat_sse_tickets (expires_at);

-- +goose Down
DROP TABLE IF EXISTS chat_sse_tickets;
