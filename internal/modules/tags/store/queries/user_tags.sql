-- name: UpsertUserTag :one
INSERT INTO user_tags (
    user_id,
    tag_id,
    visibility,
    description,
    banner_url
) VALUES (
    $1, $2, $3, $4, $5
)
ON CONFLICT (user_id, tag_id) DO UPDATE
SET updated_at = user_tags.updated_at
RETURNING *;

-- name: CreateUserTag :one
INSERT INTO user_tags (
    user_id,
    tag_id,
    visibility,
    description,
    banner_url
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: GetUserTagByUserAndSlug :one
SELECT
    ut.id,
    ut.user_id,
    ut.tag_id,
    ut.visibility,
    ut.description,
    ut.banner_url,
    ut.cover_image_url,
    ut.books_count,
    ut.last_used_at,
    ut.created_at,
    ut.updated_at,
    t.name,
    t.slug,
    t.tag_type,
    t.is_default
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE ut.user_id = $1 AND t.slug = $2
LIMIT 1;

-- name: GetPublicUserTagBySlug :one
SELECT
    ut.id,
    ut.user_id,
    ut.tag_id,
    ut.visibility,
    ut.description,
    ut.banner_url,
    ut.cover_image_url,
    ut.books_count,
    ut.last_used_at,
    ut.created_at,
    ut.updated_at,
    t.name,
    t.slug,
    t.tag_type,
    t.is_default
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE t.slug = $1 AND ut.visibility = 'public'
ORDER BY ut.books_count DESC, ut.id ASC
LIMIT 1;

-- name: ListUserTagsByUserID :many
SELECT
    ut.id,
    ut.user_id,
    ut.tag_id,
    ut.visibility,
    ut.description,
    ut.banner_url,
    ut.cover_image_url,
    ut.books_count,
    ut.last_used_at,
    ut.created_at,
    ut.updated_at,
    t.name,
    t.slug,
    t.tag_type,
    t.is_default
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE ut.user_id = $1
  AND (sqlc.arg(include_private)::boolean OR ut.visibility = 'public')
  AND (sqlc.arg(tag_type)::text = '' OR t.tag_type = sqlc.arg(tag_type)::text)
ORDER BY t.is_default DESC, ut.last_used_at DESC, ut.id DESC
LIMIT $2 OFFSET $3;

-- name: CountUserTagsByUserID :one
SELECT COUNT(*)
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE ut.user_id = $1
  AND (sqlc.arg(include_private)::boolean OR ut.visibility = 'public')
  AND (sqlc.arg(tag_type)::text = '' OR t.tag_type = sqlc.arg(tag_type)::text);

-- name: ListUserTagsForModal :many
SELECT
    ut.id,
    ut.user_id,
    ut.tag_id,
    ut.visibility,
    ut.description,
    ut.banner_url,
    ut.cover_image_url,
    ut.books_count,
    ut.last_used_at,
    ut.created_at,
    ut.updated_at,
    t.name,
    t.slug,
    t.tag_type,
    t.is_default
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE ut.user_id = $1
ORDER BY ut.last_used_at DESC, ut.id DESC;

-- name: ListPublicUserTags :many
SELECT
    ut.id,
    ut.user_id,
    ut.tag_id,
    ut.visibility,
    ut.description,
    ut.banner_url,
    ut.cover_image_url,
    ut.books_count,
    ut.last_used_at,
    ut.created_at,
    ut.updated_at,
    t.name,
    t.slug,
    t.tag_type,
    t.is_default
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE ut.visibility = 'public'
  AND ut.books_count > 0
  AND t.is_default = false
  AND (sqlc.arg(tag_type)::text = '' OR t.tag_type = sqlc.arg(tag_type)::text)
ORDER BY ut.created_at DESC, ut.id DESC
LIMIT $1 OFFSET $2;

-- name: CountPublicUserTags :one
SELECT COUNT(*)
FROM user_tags ut
JOIN tags t ON t.id = ut.tag_id
WHERE ut.visibility = 'public'
  AND ut.books_count > 0
  AND t.is_default = false
  AND (sqlc.arg(tag_type)::text = '' OR t.tag_type = sqlc.arg(tag_type)::text);

-- name: UpdateUserTagMetadata :one
UPDATE user_tags
SET visibility = COALESCE(sqlc.narg('visibility'), visibility),
    description = COALESCE(sqlc.narg('description'), description),
    banner_url = COALESCE(sqlc.narg('banner_url'), banner_url),
    updated_at = now()
WHERE user_id = $1 AND tag_id = $2
RETURNING *;

-- name: SyncUserTagStats :one
UPDATE user_tags
SET books_count = (
        SELECT COUNT(*) FROM taggings WHERE user_tag_id = $1 AND taggable_type = 'book'
    ),
    cover_image_url = $2,
    last_used_at = CASE WHEN sqlc.arg(touch_last_used)::boolean THEN now() ELSE last_used_at END,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListPublicUserTagsByBookID :many
SELECT
    MIN(t.id)::bigint AS id,
    MAX(t.name)::text AS name,
    t.slug,
    SUM(t.taggings_count)::integer AS books_count
FROM tags t
JOIN user_tags ut ON ut.tag_id = t.id
JOIN taggings tg ON tg.user_tag_id = ut.id
WHERE ut.visibility = 'public'
  AND t.is_default = false
  AND tg.taggable_type = 'book'
  AND tg.taggable_id = $1
GROUP BY t.slug
ORDER BY SUM(t.taggings_count) DESC, MIN(t.id) ASC
LIMIT $2;
