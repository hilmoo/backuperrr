-- name: InsertRunIgnoringDuplicate :execrows
INSERT INTO runs(id, agent_id, kind, trigger, command_id, status, failed_step, snapshot_id, bytes_added, files_new, files_changed, total_files, total_bytes, duration_ms, restore_path, error, warnings, started_at, finished_at, received_at)
    VALUES (sqlc.arg(id), sqlc.arg(agent_id), sqlc.arg(kind), sqlc.arg(trigger), sqlc.narg(command_id), sqlc.arg(status), sqlc.narg(failed_step), sqlc.narg(snapshot_id), sqlc.narg(bytes_added), sqlc.narg(files_new), sqlc.narg(files_changed), sqlc.narg(total_files), sqlc.narg(total_bytes), sqlc.narg(duration_ms), sqlc.narg(restore_path), sqlc.narg(error), sqlc.narg(warnings), sqlc.arg(started_at), sqlc.arg(finished_at), sqlc.arg(received_at))
ON CONFLICT (id)
    DO NOTHING;

-- name: ListRunsByAgent :many
SELECT *
FROM runs
WHERE agent_id = sqlc.arg(agent_id)
    AND (CAST(sqlc.narg(kind) AS text) IS NULL
        OR kind = sqlc.narg(kind))
ORDER BY finished_at DESC,
    id DESC
LIMIT sqlc.arg(row_limit);

-- name: GetRun :one
SELECT *
FROM runs
WHERE id = sqlc.arg(id);

-- name: ListOkBackupsBefore :many
SELECT *
FROM runs
WHERE agent_id = sqlc.arg(agent_id)
    AND kind = 'backup'
    AND status = 'ok'
    AND finished_at < sqlc.arg(BEFORE)
ORDER BY finished_at DESC
LIMIT sqlc.arg(row_limit);

-- name: ListLastBackups :many
SELECT r.*
FROM runs r
WHERE r.kind = 'backup'
    AND r.id =(
        SELECT r2.id
        FROM runs r2
        WHERE r2.agent_id = r.agent_id
            AND r2.kind = 'backup'
        ORDER BY r2.finished_at DESC,
            r2.id DESC
        LIMIT 1);

-- name: ListLastOkBackupTimes :many
SELECT agent_id,
    CAST(MAX(finished_at) AS INTEGER) AS finished_at
FROM runs
WHERE kind = 'backup'
    AND status = 'ok'
GROUP BY agent_id;

-- name: DeleteRunsBeyondNewest :execrows
DELETE FROM runs
WHERE runs.agent_id = sqlc.arg(agent_id)
    AND runs.id NOT IN (
        SELECT newest.id
        FROM runs AS newest
        WHERE newest.agent_id = sqlc.arg(agent_id)
        ORDER BY newest.finished_at DESC,
            newest.id DESC
        LIMIT sqlc.arg(keep))
AND runs.id NOT IN (
    SELECT ok.id
    FROM runs AS ok
    WHERE ok.agent_id = sqlc.arg(agent_id)
        AND ok.kind = 'backup'
        AND ok.status = 'ok'
    ORDER BY ok.finished_at DESC,
        ok.id DESC
    LIMIT 1);

