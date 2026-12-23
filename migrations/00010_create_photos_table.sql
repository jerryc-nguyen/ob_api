-- +goose Up
CREATE TABLE photos (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    attachable_type TEXT NOT NULL CHECK (attachable_type IN ('book', 'review', 'user')),
    attachable_id BIGINT NOT NULL,
    role TEXT NOT NULL DEFAULT 'photo' CHECK (role IN ('photo', 'cover', 'avatar', 'wall_cover')),
    file_path TEXT NOT NULL,
    thumb_path TEXT NOT NULL DEFAULT '',
    file_name TEXT NOT NULL DEFAULT '',
    file_type TEXT NOT NULL DEFAULT '',
    file_size INTEGER NOT NULL DEFAULT 0,
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    nth INTEGER NOT NULL DEFAULT 0,
    uploader_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_photos_attachable ON photos (attachable_type, attachable_id, role, nth, id);

DROP TABLE IF EXISTS book_attachments;

-- +goose Down
CREATE TABLE book_attachments (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    book_id BIGINT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    file_url TEXT NOT NULL,
    nth INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_book_attachments_book_nth ON book_attachments (book_id, nth);

DROP TABLE IF EXISTS photos;
