-- name: GetTagging :one
SELECT * FROM taggings
WHERE tag_id = $1
  AND taggable_type = $2
  AND taggable_id = $3
  AND tagger_id = $4
  AND context = $5
LIMIT 1;

-- name: GetTaggingByID :one
SELECT * FROM taggings
WHERE id = $1
LIMIT 1;

-- name: CreateTagging :one
INSERT INTO taggings (
    tag_id,
    user_tag_id,
    taggable_type,
    taggable_id,
    tagger_id,
    context
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING *;

-- name: DeleteTaggingByID :exec
DELETE FROM taggings
WHERE id = $1;

-- name: ListTaggingsByUserTag :many
SELECT * FROM taggings
WHERE user_tag_id = $1
ORDER BY sort_value_1 DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountTaggingsByUserTag :one
SELECT COUNT(*) FROM taggings
WHERE user_tag_id = $1;

-- name: ListTagIDsByTaggerAndItem :many
SELECT DISTINCT tag_id FROM taggings
WHERE tagger_id = $1
  AND taggable_type = $2
  AND taggable_id = $3;

-- name: ListBookTaggingsByTagger :many
SELECT id, tag_id, user_tag_id
FROM taggings
WHERE tagger_id = $1
  AND taggable_type = 'book'
  AND taggable_id = $2;

-- name: GetLatestBookIDByUserTag :one
SELECT taggable_id FROM taggings
WHERE user_tag_id = $1
  AND taggable_type = 'book'
ORDER BY created_at DESC, id DESC
LIMIT 1;

-- name: UpdateTaggingSortValue1 :exec
UPDATE taggings
SET sort_value_1 = $2,
    updated_at = now()
WHERE id = $1;

-- name: CountDistinctBooksByTagSlug :one
SELECT COUNT(DISTINCT tg.taggable_id)
FROM taggings tg
JOIN tags t ON t.id = tg.tag_id
LEFT JOIN user_tags ut ON ut.id = tg.user_tag_id
WHERE t.slug = $1
  AND tg.taggable_type = 'book'
  AND (tg.user_tag_id IS NULL OR ut.visibility = 'public');

-- name: ListDistinctBooksByTagSlug :many
SELECT
    MAX(tg.id)::bigint AS id,
    tg.taggable_id,
    MAX(tg.sort_value_1)::integer AS sort_value_1
FROM taggings tg
JOIN tags t ON t.id = tg.tag_id
LEFT JOIN user_tags ut ON ut.id = tg.user_tag_id
WHERE t.slug = $1
  AND tg.taggable_type = 'book'
  AND (tg.user_tag_id IS NULL OR ut.visibility = 'public')
GROUP BY tg.taggable_id
ORDER BY MAX(tg.sort_value_1) DESC, MAX(tg.id) DESC
LIMIT $2 OFFSET $3;
