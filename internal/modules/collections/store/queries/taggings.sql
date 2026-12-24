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
