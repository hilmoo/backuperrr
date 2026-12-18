-- name: CreatePolicy :exec
INSERT INTO policies(id, app_id, version, schedule, max_age_seconds)
    VALUES (sqlc.arg(id), sqlc.arg(app_id), sqlc.arg(version), sqlc.arg(schedule), sqlc.arg(max_age_seconds));

-- name: GetLatestPolicy :one
SELECT id,
    app_id,
    version,
    schedule,
    max_age_seconds,
    created_at
FROM policies
WHERE app_id = sqlc.arg(app_id)
ORDER BY version DESC
LIMIT 1;

