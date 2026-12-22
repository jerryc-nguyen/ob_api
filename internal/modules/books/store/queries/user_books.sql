-- name: ListActiveUserBooksByUserID :many
SELECT
    ub.id AS user_book_id,
    ub.user_id,
    ub.book_id,
    ub.custom_name,
    ub.custom_author,
    ub.custom_description,
    ub.created_at AS user_book_created_at,
    b.slug,
    b.product_key,
    b.name,
    b.author,
    b.isbn13,
    b.description,
    b.cover_image_url,
    b.rating_average,
    b.rating_count,
    b.owners_count
FROM user_books ub
INNER JOIN books b ON b.id = ub.book_id
WHERE ub.user_id = $1 AND ub.deleted_at IS NULL
ORDER BY ub.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountActiveUserBooksByUserID :one
SELECT COUNT(*) FROM user_books
WHERE user_id = $1 AND deleted_at IS NULL;

-- name: GetActiveUserBookByID :one
SELECT
    ub.id AS user_book_id,
    ub.user_id,
    ub.book_id,
    ub.custom_name,
    ub.custom_author,
    ub.custom_description,
    ub.created_at AS user_book_created_at,
    b.slug,
    b.product_key,
    b.name,
    b.author,
    b.isbn13,
    b.description,
    b.cover_image_url,
    b.rating_average,
    b.rating_count,
    b.owners_count
FROM user_books ub
INNER JOIN books b ON b.id = ub.book_id
WHERE ub.id = $1 AND ub.deleted_at IS NULL
LIMIT 1;

-- name: GetActiveUserBookByUserAndBook :one
SELECT
    ub.id AS user_book_id,
    ub.user_id,
    ub.book_id,
    ub.custom_name,
    ub.custom_author,
    ub.custom_description,
    ub.created_at AS user_book_created_at,
    b.slug,
    b.product_key,
    b.name,
    b.author,
    b.isbn13,
    b.description,
    b.cover_image_url,
    b.rating_average,
    b.rating_count,
    b.owners_count
FROM user_books ub
INNER JOIN books b ON b.id = ub.book_id
WHERE ub.user_id = $1 AND ub.book_id = $2 AND ub.deleted_at IS NULL
LIMIT 1;

-- name: CreateUserBook :one
INSERT INTO user_books (
    user_id,
    book_id,
    custom_name,
    custom_author,
    custom_description
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: UpdateUserBookCustomFields :one
UPDATE user_books
SET
    custom_name = COALESCE(sqlc.narg('custom_name'), custom_name),
    custom_author = COALESCE(sqlc.narg('custom_author'), custom_author),
    custom_description = COALESCE(sqlc.narg('custom_description'), custom_description),
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteUserBook :one
UPDATE user_books
SET deleted_at = now(),
    updated_at = now()
WHERE id = $1 AND deleted_at IS NULL
RETURNING *;
