-- name: CreateAlert :exec
INSERT INTO alerts(id, app_id, source, kind, message)
    VALUES (sqlc.arg(id), sqlc.arg(app_id), sqlc.arg(source), sqlc.arg(kind), sqlc.arg(message));

-- name: ListOpenAlerts :many
SELECT id,
    app_id,
    source,
    kind,
    message,
    resolved_at,
    created_at
FROM alerts
WHERE resolved_at IS NULL
ORDER BY created_at DESC,
    id DESC;

