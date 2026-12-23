-- +goose Up
CREATE TABLE uploaded_images (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL,
    folder TEXT NOT NULL,
    s3_key TEXT NOT NULL UNIQUE,
    s3_url TEXT NOT NULL UNIQUE,
    file_name TEXT NOT NULL DEFAULT '',
    file_size BIGINT NOT NULL DEFAULT 0,
    content_type TEXT NOT NULL DEFAULT '',
    width INTEGER NOT NULL DEFAULT 0,
    height INTEGER NOT NULL DEFAULT 0,
    attachable_type TEXT,
    attachable_id BIGINT,
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'attached', 'orphaned')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_uploaded_images_user_created ON uploaded_images (user_id, created_at DESC);
CREATE INDEX idx_uploaded_images_attachable ON uploaded_images (attachable_type, attachable_id)
    WHERE attachable_type IS NOT NULL;
CREATE INDEX idx_uploaded_images_status_created ON uploaded_images (status, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS uploaded_images;
