-- name: ListReviewsLatest :many
SELECT * FROM reviews
WHERE deleted_at IS NULL
  AND status = 'published'
  AND (sqlc.narg('user_id')::bigint IS NULL OR user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('book_id')::bigint IS NULL OR book_id = sqlc.narg('book_id'))
ORDER BY COALESCE(published_at, created_at) DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: ListReviewsMostFavorited :many
SELECT * FROM reviews
WHERE deleted_at IS NULL
  AND status = 'published'
  AND (sqlc.narg('user_id')::bigint IS NULL OR user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('book_id')::bigint IS NULL OR book_id = sqlc.narg('book_id'))
ORDER BY cached_votes_up DESC, created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountReviews :one
SELECT COUNT(*) FROM reviews
WHERE deleted_at IS NULL
  AND status = 'published'
  AND (sqlc.narg('user_id')::bigint IS NULL OR user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('book_id')::bigint IS NULL OR book_id = sqlc.narg('book_id'));

-- name: GetActiveReviewByID :one
SELECT * FROM reviews
WHERE id = $1 AND deleted_at IS NULL
LIMIT 1;

-- name: GetMyOriginReviewByBook :one
SELECT * FROM reviews
WHERE user_id = $1
  AND book_id = $2
  AND confirmed_origin = true
  AND deleted_at IS NULL
ORDER BY CASE WHEN status = 'draft' THEN 0 ELSE 1 END, updated_at DESC, id DESC
LIMIT 1;

-- name: CreateReview :one
INSERT INTO reviews (
    user_id,
    book_id,
    product_key,
    title,
    content,
    content_html,
    content_json,
    vote_star,
    confirmed_origin,
    status,
    published_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: UpdateReview :one
UPDATE reviews
SET
    title = COALESCE(sqlc.narg('title'), title),
    content = COALESCE(sqlc.narg('content'), content),
    content_html = COALESCE(sqlc.narg('content_html'), content_html),
    content_json = COALESCE(sqlc.narg('content_json'), content_json),
    vote_star = COALESCE(sqlc.narg('vote_star'), vote_star),
    status = COALESCE(sqlc.narg('status'), status),
    published_at = COALESCE(sqlc.narg('published_at'), published_at),
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteReview :one
UPDATE reviews
SET deleted_at = now(),
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SyncReviewCommentsCount :exec
UPDATE reviews
SET comments_count = (
        SELECT COUNT(*) FROM comments WHERE commentable_type = 'Post' AND commentable_id = $1
    ),
    updated_at = now()
WHERE id = $1;

-- name: UpdateReviewCachedVotesUp :exec
UPDATE reviews
SET cached_votes_up = $2,
    updated_at = now()
WHERE id = $1;

-- name: GetBookRatingStats :one
SELECT
    COUNT(*)::integer AS total_count,
    COALESCE(AVG(vote_star) FILTER (WHERE vote_star > 0), 0)::double precision AS avg_rating
FROM reviews
WHERE book_id = $1 AND deleted_at IS NULL AND status = 'published';
