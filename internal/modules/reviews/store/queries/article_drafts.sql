-- name: GetReviewDraftByUserAndBook :one
SELECT * FROM article_drafts
WHERE user_id = $1
  AND kind = 'review'
  AND book_id = $2
LIMIT 1;

-- name: GetArticleDraftByID :one
SELECT * FROM article_drafts
WHERE id = $1
LIMIT 1;

-- name: UpsertReviewDraft :one
INSERT INTO article_drafts (
    user_id,
    kind,
    book_id,
    review_id,
    title,
    content,
    content_html,
    content_json,
    vote_star
) VALUES (
    $1, 'review', $2, $3, $4, $5, $6, $7, $8
)
ON CONFLICT (user_id, book_id) WHERE kind = 'review' AND book_id IS NOT NULL
DO UPDATE SET
    review_id = COALESCE(EXCLUDED.review_id, article_drafts.review_id),
    title = EXCLUDED.title,
    content = EXCLUDED.content,
    content_html = EXCLUDED.content_html,
    content_json = EXCLUDED.content_json,
    vote_star = EXCLUDED.vote_star,
    updated_at = now()
RETURNING *;

-- name: DeleteArticleDraftByID :execrows
DELETE FROM article_drafts
WHERE id = $1 AND user_id = $2;

-- name: DeleteReviewDraftByUserAndBook :many
DELETE FROM article_drafts
WHERE user_id = $1 AND kind = 'review' AND book_id = $2
RETURNING id;
