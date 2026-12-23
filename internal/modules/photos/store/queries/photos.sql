-- name: ListPhotosByAttachable :many
SELECT id, attachable_type, attachable_id, role, file_path, thumb_path, width, height, nth
FROM photos
WHERE attachable_type = $1 AND attachable_id = $2
ORDER BY nth ASC, id ASC;

-- name: ListPhotosByAttachableIDs :many
SELECT id, attachable_type, attachable_id, role, file_path, thumb_path, width, height, nth
FROM photos
WHERE attachable_type = $1 AND attachable_id = ANY($2::bigint[])
ORDER BY attachable_id ASC, nth ASC, id ASC;
