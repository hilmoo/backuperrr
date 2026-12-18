-- name: InsertSnapshotIgnoringDuplicate :exec
INSERT INTO snapshots(id, agent_id, snapshot_id, taken_at, first_seen_at, paths_json, tags_json)
    VALUES (sqlc.arg(id), sqlc.arg(agent_id), sqlc.arg(snapshot_id), sqlc.arg(taken_at), sqlc.arg(first_seen_at), sqlc.arg(paths_json), sqlc.arg(tags_json))
ON CONFLICT (agent_id, snapshot_id)
    DO NOTHING;

-- name: ListSnapshotsByAgent :many
SELECT *
FROM snapshots
WHERE agent_id = sqlc.arg(agent_id)
ORDER BY first_seen_at DESC,
    id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetSnapshotByAgent :one
SELECT *
FROM snapshots
WHERE agent_id = sqlc.arg(agent_id)
    AND (snapshot_id = sqlc.arg(snapshot_id)
        OR substr(snapshot_id, 1, 8) = sqlc.arg(snapshot_id));

-- name: GetLatestSnapshot :one
SELECT *
FROM snapshots
WHERE agent_id = sqlc.arg(agent_id)
ORDER BY first_seen_at DESC,
    id DESC
LIMIT 1;

