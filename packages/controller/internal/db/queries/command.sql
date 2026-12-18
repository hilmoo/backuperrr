-- name: CreateCommand :exec
INSERT INTO commands(id, agent_id, type, snapshot_id, created_at)
    VALUES (sqlc.arg(id), sqlc.arg(agent_id), sqlc.arg(type), sqlc.narg(snapshot_id), sqlc.arg(created_at));

-- name: ListPendingCommands :many
SELECT *
FROM commands
WHERE agent_id = sqlc.arg(agent_id)
    AND status = 'pending'
ORDER BY id;

-- name: MarkCommandsDelivered :exec
UPDATE
    commands
SET status = 'delivered',
    delivered_at = sqlc.arg(delivered_at)
WHERE id IN (sqlc.slice(ids));

-- name: FinishCommand :exec
UPDATE
    commands
SET status = sqlc.arg(status),
    result = sqlc.narg(result),
    finished_at = sqlc.arg(finished_at)
WHERE id = sqlc.arg(id)
    AND agent_id = sqlc.arg(agent_id)
    AND status IN ('pending', 'delivered');

-- name: ListCommandsByAgent :many
SELECT *
FROM commands
WHERE agent_id = sqlc.arg(agent_id)
ORDER BY created_at DESC,
    id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetLastCommandCreatedAt :one
SELECT CAST(COALESCE(MAX(created_at), 0) AS INTEGER) AS created_at
FROM commands
WHERE agent_id = sqlc.arg(agent_id)
    AND type = sqlc.arg(type);

