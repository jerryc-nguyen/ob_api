-- name: ListRecentBooks :many
SELECT * FROM books
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountRecentBooks :one
SELECT COUNT(*) FROM books;

-- name: ListTrendingBooks :many
SELECT * FROM books
WHERE rating_count > 10 AND rating_average >= 4.0
ORDER BY rating_average DESC, rating_count DESC
LIMIT $1 OFFSET $2;

-- name: CountTrendingBooks :one
SELECT COUNT(*) FROM books
WHERE rating_count > 10 AND rating_average >= 4.0;

-- name: ListPopularBooks :many
SELECT * FROM books
WHERE rating_count > 50
ORDER BY rating_count DESC
LIMIT $1 OFFSET $2;

-- name: CountPopularBooks :one
SELECT COUNT(*) FROM books
WHERE rating_count > 50;

-- name: GetBookBySlug :one
SELECT * FROM books WHERE slug = $1 LIMIT 1;

-- name: GetBookByProductKey :one
SELECT * FROM books WHERE product_key = $1 LIMIT 1;

-- name: GetBookBySourceKey :one
SELECT * FROM books WHERE source_key = $1 LIMIT 1;

-- name: UpdateBookSourceKeyIfEmpty :exec
UPDATE books
SET source_key = $2,
    updated_at = now()
WHERE books.id = $1
  AND books.source_key = ''
  AND NOT EXISTS (SELECT 1 FROM books b2 WHERE b2.source_key = $2);

-- name: GetBookByID :one
SELECT * FROM books WHERE id = $1 LIMIT 1;

-- name: GetBooksByIDs :many
SELECT * FROM books WHERE id = ANY($1::bigint[]);

-- name: CreateBook :one
INSERT INTO books (
    slug,
    product_key,
    source_key,
    name,
    author,
    isbn13,
    description,
    cover_image_url,
    image_urls,
    publisher,
    company,
    translator,
    page_count,
    size,
    cover_type,
    published_at,
    owners_count
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
)
RETURNING *;

-- name: IncrementBookOwnersCount :one
UPDATE books
SET owners_count = owners_count + $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DecrementBookOwnersCount :one
UPDATE books
SET owners_count = GREATEST(owners_count - 1, 0),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateBookRating :one
UPDATE books
SET
    rating_count = $2,
    rating_average = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;
