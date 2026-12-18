-- name: UpsertWorkerState :exec
INSERT INTO worker_state(id, last_sync_at, version)
    VALUES (1, sqlc.arg(last_sync_at), sqlc.arg(version))
ON CONFLICT (id)
    DO UPDATE SET
        last_sync_at = excluded.last_sync_at,
        version = excluded.version;

-- name: GetWorkerState :one
SELECT *
FROM worker_state
WHERE id = 1;

