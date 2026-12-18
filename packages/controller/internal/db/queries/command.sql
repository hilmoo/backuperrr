-- name: CreateCommand :exec
INSERT INTO commands(id, app_id, type)
    VALUES (sqlc.arg(id), sqlc.arg(app_id), sqlc.arg(type));

-- name: ListPendingCommands :many
SELECT id,
    app_id,
    type,
    delivered_at,
    created_at
FROM commands
WHERE app_id = sqlc.arg(app_id)
    AND delivered_at IS NULL
ORDER BY id;

-- name: MarkCommandsDelivered :exec
UPDATE
    commands
SET delivered_at = sqlc.arg(delivered_at)
WHERE id IN (sqlc.slice(ids));

