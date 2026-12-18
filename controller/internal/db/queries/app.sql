-- name: CreateApp :one
INSERT INTO apps(id, name, token_hash)
    VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(token_hash))
RETURNING id, name, token_hash, agent_version, last_sync_at, created_at;

-- name: GetAppByTokenHash :one
SELECT id,
    name,
    token_hash,
    agent_version,
    last_sync_at,
    created_at
FROM apps
WHERE token_hash = sqlc.arg(token_hash);

-- name: GetAppByName :one
SELECT id,
    name,
    token_hash,
    agent_version,
    last_sync_at,
    created_at
FROM apps
WHERE name = sqlc.arg(name);

-- name: GetAppWithPolicy :one
SELECT a.id,
    a.name,
    a.agent_version,
    a.last_sync_at,
    a.created_at,
    p.version AS policy_version,
    p.schedule,
    p.max_age_seconds
FROM apps a
    JOIN policies p ON p.app_id = a.id
WHERE a.id = sqlc.arg(id)
ORDER BY p.version DESC
LIMIT 1;

-- name: ListAppsWithPolicy :many
SELECT a.id,
    a.name,
    a.agent_version,
    a.last_sync_at,
    a.created_at,
    p.version AS policy_version,
    p.schedule,
    p.max_age_seconds
FROM apps a
    JOIN policies p ON p.app_id = a.id
WHERE p.version =(
        SELECT MAX(version)
        FROM policies
        WHERE app_id = a.id)
ORDER BY a.name;

-- name: UpdateAppSync :exec
UPDATE
    apps
SET agent_version = sqlc.arg(agent_version),
    last_sync_at = sqlc.arg(last_sync_at)
WHERE id = sqlc.arg(id);

