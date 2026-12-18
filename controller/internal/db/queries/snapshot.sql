-- name: InsertSnapshotIgnoringDuplicate :exec
INSERT INTO snapshots(id, app_id, snapshot_id, taken_at, first_seen_at)
    VALUES (sqlc.arg(id), sqlc.arg(app_id), sqlc.arg(snapshot_id), sqlc.arg(taken_at), sqlc.arg(first_seen_at))
ON CONFLICT (app_id, snapshot_id)
    DO NOTHING;

