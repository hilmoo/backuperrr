-- name: InsertRunIgnoringDuplicate :exec
INSERT INTO runs(id, app_id, status, snapshot_id, bytes_added, error, started_at, finished_at)
    VALUES (sqlc.arg(id), sqlc.arg(app_id), sqlc.arg(status), sqlc.arg(snapshot_id), sqlc.arg(bytes_added), sqlc.arg(error), sqlc.arg(started_at), sqlc.arg(finished_at))
ON CONFLICT (id)
    DO NOTHING;

-- name: ListRunsByApp :many
SELECT id,
    app_id,
    status,
    snapshot_id,
    bytes_added,
    error,
    started_at,
    finished_at,
    received_at
FROM runs
WHERE app_id = sqlc.arg(app_id)
ORDER BY finished_at DESC
LIMIT sqlc.arg( LIMIT);

