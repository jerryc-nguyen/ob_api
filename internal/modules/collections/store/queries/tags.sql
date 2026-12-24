-- name: ListDefaultTags :many
SELECT * FROM tags
WHERE is_default = true
ORDER BY id ASC;

-- name: UpsertTag :one
INSERT INTO tags (
    name,
    slug,
    tag_type,
    is_default
) VALUES (
    $1, $2, $3, false
)
ON CONFLICT (slug, tag_type) DO UPDATE
SET updated_at = tags.updated_at
RETURNING *;

-- name: GetTagBySlugAndType :one
SELECT * FROM tags
WHERE slug = $1 AND tag_type = $2
LIMIT 1;

-- name: GetTagBySlug :one
SELECT * FROM tags
WHERE slug = $1
ORDER BY is_default DESC, taggings_count DESC, id ASC
LIMIT 1;

-- name: GetDefaultTagBySlug :one
SELECT * FROM tags
WHERE slug = $1 AND is_default = true
LIMIT 1;

-- name: SyncTagTaggingsCount :one
UPDATE tags
SET taggings_count = (
        SELECT COUNT(*) FROM taggings WHERE tag_id = $1
    ),
    updated_at = now()
WHERE id = $1
RETURNING *;
