-- +goose Up
CREATE TABLE users (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    slug TEXT NOT NULL UNIQUE,
    avatar_url TEXT NOT NULL DEFAULT '',
    about TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL DEFAULT 'owner',
    available_books_count INTEGER NOT NULL DEFAULT 0,
    sign_in_count INTEGER NOT NULL DEFAULT 0,
    last_sign_in_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX idx_users_lower_email ON users (LOWER(email)) WHERE email <> '';

CREATE TABLE oauth_accounts (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    uid TEXT NOT NULL,
    email TEXT NOT NULL DEFAULT '',
    oauth_name TEXT NOT NULL DEFAULT '',
    oauth_avatar TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_oauth_accounts_provider_uid UNIQUE (provider, uid)
);

CREATE INDEX idx_oauth_accounts_user_id ON oauth_accounts (user_id);

-- +goose Down
DROP TABLE IF EXISTS oauth_accounts;
DROP TABLE IF EXISTS users;
