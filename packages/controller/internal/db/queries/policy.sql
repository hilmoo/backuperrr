-- name: CreatePolicy :exec
INSERT INTO policies(id, agent_id, version, schedule, max_age_seconds, enabled, keep_within_seconds, keep_daily, keep_weekly, keep_monthly)
    VALUES (sqlc.arg(id), sqlc.arg(agent_id), sqlc.arg(version), sqlc.arg(schedule), sqlc.arg(max_age_seconds), sqlc.arg(enabled), sqlc.narg(keep_within_seconds), sqlc.narg(keep_daily), sqlc.narg(keep_weekly), sqlc.narg(keep_monthly));

-- name: GetLatestPolicy :one
SELECT *
FROM policies
WHERE agent_id = sqlc.arg(agent_id)
ORDER BY version DESC
LIMIT 1;

-- name: ListLatestPolicies :many
SELECT p.*
FROM policies p
WHERE p.version =(
        SELECT MAX(version)
        FROM policies
        WHERE agent_id = p.agent_id);

