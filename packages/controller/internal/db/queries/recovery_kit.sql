-- name: CreateRecoveryKit :exec
INSERT INTO recovery_kits(id, agent_id, ciphertext, credentials_version)
    VALUES (sqlc.arg(id), sqlc.arg(agent_id), sqlc.arg(ciphertext), sqlc.arg(credentials_version));

-- name: GetLatestRecoveryKit :one
SELECT *
FROM recovery_kits
WHERE agent_id = sqlc.arg(agent_id)
ORDER BY credentials_version DESC,
    created_at DESC
LIMIT 1;

-- name: MarkRecoveryKitDownloaded :execrows
UPDATE
    recovery_kits
SET downloaded_at = sqlc.arg(downloaded_at)
WHERE agent_id = sqlc.arg(agent_id)
    AND downloaded_at IS NULL;

