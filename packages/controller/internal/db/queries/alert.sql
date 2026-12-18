-- name: CreateAlert :exec
INSERT INTO alerts(id, agent_id, source, kind, message, last_seen_at)
    VALUES (sqlc.arg(id), sqlc.narg(agent_id), sqlc.arg(source), sqlc.arg(kind), sqlc.arg(message), sqlc.arg(now));

-- name: GetOpenAlert :one
SELECT *
FROM alerts
WHERE agent_id IS sqlc.narg(agent_id)
    AND kind = sqlc.arg(kind)
    AND resolved_at IS NULL;

-- name: BumpAlert :exec
UPDATE
    alerts
SET count = count + 1,
    last_seen_at = sqlc.arg(now),
    message = sqlc.arg(message)
WHERE id = sqlc.arg(id);

-- name: ResolveOpenAlert :exec
UPDATE
    alerts
SET resolved_at = sqlc.arg(now)
WHERE agent_id IS sqlc.narg(agent_id)
    AND kind = sqlc.arg(kind)
    AND resolved_at IS NULL;

-- name: ResolveAlertByID :execrows
UPDATE
    alerts
SET resolved_at = sqlc.arg(now)
WHERE id = sqlc.arg(id)
    AND resolved_at IS NULL;

-- name: GetAlert :one
SELECT *
FROM alerts
WHERE id = sqlc.arg(id);

-- name: ListAlerts :many
SELECT al.*,
    a.name AS agent_name
FROM alerts al
    LEFT JOIN agents a ON a.id = al.agent_id
WHERE (CAST(sqlc.arg(open_only) AS boolean) = 0
    OR al.resolved_at IS NULL)
AND (CAST(sqlc.narg(agent_id) AS text) IS NULL
    OR al.agent_id = sqlc.narg(agent_id))
ORDER BY al.last_seen_at DESC,
    al.id DESC
LIMIT 500;

-- name: ListAlertsToNotify :many
SELECT al.*,
    a.name AS agent_name
FROM alerts al
    LEFT JOIN agents a ON a.id = al.agent_id
WHERE (al.resolved_at IS NULL
    AND (al.notified_at IS NULL
        OR al.notified_at <= CAST(sqlc.arg(remind_before) AS integer)))
    OR (al.resolved_at IS NOT NULL
        AND al.notified_at IS NOT NULL
        AND al.resolve_notified_at IS NULL)
ORDER BY al.created_at;

-- name: MarkAlertNotified :exec
UPDATE
    alerts
SET notified_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: MarkAlertResolveNotified :exec
UPDATE
    alerts
SET resolve_notified_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

