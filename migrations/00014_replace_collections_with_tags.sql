-- +goose Up
CREATE TABLE tags (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    tag_type TEXT NOT NULL DEFAULT 'collection'
        CHECK (tag_type IN ('shelf', 'collection', 'hashtag', 'vote', 'obook_data')),
    is_default BOOLEAN NOT NULL DEFAULT false,
    taggings_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_tags_slug_type UNIQUE (slug, tag_type)
);

CREATE INDEX idx_tags_default ON tags (id) WHERE is_default = true;
CREATE INDEX idx_tags_type_count ON tags (tag_type, taggings_count DESC);

CREATE TABLE user_tags (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tag_id BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    visibility TEXT NOT NULL DEFAULT 'public'
        CHECK (visibility IN ('public', 'private')),
    description TEXT NOT NULL DEFAULT '',
    banner_url TEXT NOT NULL DEFAULT '',
    cover_image_url TEXT NOT NULL DEFAULT '',
    books_count INTEGER NOT NULL DEFAULT 0,
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_user_tags_user_tag UNIQUE (user_id, tag_id)
);

CREATE INDEX idx_user_tags_user_recent ON user_tags (user_id, last_used_at DESC);
CREATE INDEX idx_user_tags_public_feed ON user_tags (created_at DESC)
    WHERE visibility = 'public' AND books_count > 0;

CREATE TABLE taggings (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    tag_id BIGINT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    user_tag_id BIGINT REFERENCES user_tags(id) ON DELETE CASCADE,
    taggable_type TEXT NOT NULL DEFAULT 'book'
        CHECK (taggable_type IN ('book', 'review', 'photo')),
    taggable_id BIGINT NOT NULL,
    tagger_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    context TEXT NOT NULL DEFAULT 'collection'
        CHECK (context IN ('shelf', 'collection', 'hashtag', 'vote', 'obook_data')),
    sort_value_1 INTEGER NOT NULL DEFAULT 0,
    sort_value_2 INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_taggings_entry UNIQUE NULLS NOT DISTINCT
        (tag_id, taggable_type, taggable_id, tagger_id, context)
);

CREATE INDEX idx_taggings_user_tag_sort ON taggings (user_tag_id, sort_value_1 DESC, id DESC);
CREATE INDEX idx_taggings_taggable ON taggings (taggable_type, taggable_id);
CREATE INDEX idx_taggings_tagger_item ON taggings (tagger_id, taggable_type, taggable_id);

-- Seed the 2 shared default shelves
INSERT INTO tags (name, slug, tag_type, is_default)
VALUES
    ('Đã đọc', 'da-doc', 'shelf', true),
    ('Yêu thích', 'yeu-thich', 'shelf', true)
ON CONFLICT (slug, tag_type) DO NOTHING;

-- Migrate legacy collections -> tags (map legacy default shelves to shared tags; keep is_default=true only for da-doc & yeu-thich)
INSERT INTO tags (name, slug, tag_type, is_default, created_at, updated_at)
SELECT DISTINCT ON (mapped_slug, c.collection_type)
    mapped_name,
    mapped_slug,
    c.collection_type,
    false,
    c.created_at,
    c.updated_at
FROM (
    SELECT
        c.*,
        CASE
            WHEN c.is_default AND (c.slug LIKE 'read-%' OR c.name = 'Sách đã đọc') THEN 'da-doc'
            WHEN c.is_default AND (c.slug LIKE 'favorited-%' OR c.name = 'Sách yêu thích') THEN 'yeu-thich'
            WHEN c.is_default AND (c.slug LIKE 'will-read-%' OR c.name = 'Sách muốn đọc') THEN 'sach-muon-doc'
            WHEN c.is_default AND (c.slug LIKE 'reading-%' OR c.name = 'Sách đang đọc') THEN 'sach-dang-doc'
            ELSE c.slug
        END AS mapped_slug,
        CASE
            WHEN c.is_default AND (c.slug LIKE 'read-%' OR c.name = 'Sách đã đọc') THEN 'Đã đọc'
            WHEN c.is_default AND (c.slug LIKE 'favorited-%' OR c.name = 'Sách yêu thích') THEN 'Yêu thích'
            ELSE c.name
        END AS mapped_name
    FROM collections c
    WHERE NOT (c.is_default = true AND c.books_count = 0)
) c
ORDER BY mapped_slug, c.collection_type, c.id ASC
ON CONFLICT (slug, tag_type) DO NOTHING;

-- Migrate legacy collections -> user_tags (skip empty default shelves)
INSERT INTO user_tags (
    user_id,
    tag_id,
    visibility,
    description,
    banner_url,
    cover_image_url,
    books_count,
    last_used_at,
    created_at,
    updated_at
)
SELECT DISTINCT ON (c.owner_id, t.id)
    c.owner_id,
    t.id,
    'public',
    c.description,
    c.banner_url,
    COALESCE((
        SELECT b.cover_image_url
        FROM collection_books cb
        JOIN books b ON b.id = cb.book_id
        WHERE cb.collection_id = c.id
        ORDER BY cb.created_at DESC, cb.id DESC
        LIMIT 1
    ), ''),
    c.books_count,
    c.updated_at,
    c.created_at,
    c.updated_at
FROM (
    SELECT
        c.*,
        CASE
            WHEN c.is_default AND (c.slug LIKE 'read-%' OR c.name = 'Sách đã đọc') THEN 'da-doc'
            WHEN c.is_default AND (c.slug LIKE 'favorited-%' OR c.name = 'Sách yêu thích') THEN 'yeu-thich'
            WHEN c.is_default AND (c.slug LIKE 'will-read-%' OR c.name = 'Sách muốn đọc') THEN 'sach-muon-doc'
            WHEN c.is_default AND (c.slug LIKE 'reading-%' OR c.name = 'Sách đang đọc') THEN 'sach-dang-doc'
            ELSE c.slug
        END AS mapped_slug
    FROM collections c
    WHERE NOT (c.is_default = true AND c.books_count = 0)
) c
JOIN tags t ON t.slug = c.mapped_slug AND t.tag_type = c.collection_type
JOIN users u ON u.id = c.owner_id
ORDER BY c.owner_id, t.id, c.id ASC
ON CONFLICT (user_id, tag_id) DO NOTHING;

-- Migrate legacy collection_books -> taggings preserving id for existing votes
INSERT INTO taggings (
    id,
    tag_id,
    user_tag_id,
    taggable_type,
    taggable_id,
    tagger_id,
    context,
    sort_value_1,
    sort_value_2,
    created_at,
    updated_at
) OVERRIDING SYSTEM VALUE
SELECT
    cb.id,
    t.id,
    ut.id,
    'book',
    cb.book_id,
    c.owner_id,
    c.collection_type,
    cb.votes_count,
    0,
    cb.created_at,
    cb.updated_at
FROM collection_books cb
JOIN (
    SELECT
        c.*,
        CASE
            WHEN c.is_default AND (c.slug LIKE 'read-%' OR c.name = 'Sách đã đọc') THEN 'da-doc'
            WHEN c.is_default AND (c.slug LIKE 'favorited-%' OR c.name = 'Sách yêu thích') THEN 'yeu-thich'
            WHEN c.is_default AND (c.slug LIKE 'will-read-%' OR c.name = 'Sách muốn đọc') THEN 'sach-muon-doc'
            WHEN c.is_default AND (c.slug LIKE 'reading-%' OR c.name = 'Sách đang đọc') THEN 'sach-dang-doc'
            ELSE c.slug
        END AS mapped_slug
    FROM collections c
) c ON c.id = cb.collection_id
JOIN tags t ON t.slug = c.mapped_slug AND t.tag_type = c.collection_type
JOIN user_tags ut ON ut.user_id = c.owner_id AND ut.tag_id = t.id
ON CONFLICT DO NOTHING;

SELECT setval(
    pg_get_serial_sequence('taggings', 'id'),
    COALESCE((SELECT MAX(id) FROM taggings), 1),
    true
);

UPDATE tags t
SET taggings_count = (
    SELECT COUNT(*) FROM taggings tg WHERE tg.tag_id = t.id
);

UPDATE user_tags ut
SET books_count = (
    SELECT COUNT(*) FROM taggings tg WHERE tg.user_tag_id = ut.id AND tg.taggable_type = 'book'
);

DROP TABLE IF EXISTS collection_books;
DROP TABLE IF EXISTS collections;

-- +goose Down
CREATE TABLE collections (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id BIGINT NOT NULL,
    name TEXT NOT NULL,
    slug TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    banner_url TEXT NOT NULL DEFAULT '',
    collection_type TEXT NOT NULL DEFAULT 'collection' CHECK (collection_type IN ('collection', 'shelf', 'vote', 'obook_data')),
    is_default BOOLEAN NOT NULL DEFAULT false,
    books_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_collections_owner_created ON collections (owner_id, created_at DESC);
CREATE INDEX idx_collections_public_list ON collections (created_at DESC) WHERE is_default = false AND books_count > 0;

CREATE TABLE collection_books (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    collection_id BIGINT NOT NULL REFERENCES collections(id) ON DELETE CASCADE,
    book_id BIGINT NOT NULL,
    votes_count INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_collection_books_col_book UNIQUE (collection_id, book_id)
);

CREATE INDEX idx_collection_books_col_votes ON collection_books (collection_id, votes_count DESC, id DESC);
CREATE INDEX idx_collection_books_book_id ON collection_books (book_id);

DROP TABLE IF EXISTS taggings;
DROP TABLE IF EXISTS user_tags;
DROP TABLE IF EXISTS tags;
