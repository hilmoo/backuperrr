-- name: CreateAgent :exec
INSERT INTO agents(id, name, token_hash)
    VALUES (sqlc.arg(id), sqlc.arg(name), sqlc.arg(token_hash));

-- name: GetAgent :one
SELECT *
FROM agents
WHERE id = sqlc.arg(id);

-- name: GetAgentByTokenHash :one
SELECT *
FROM agents
WHERE token_hash = sqlc.arg(token_hash);

-- name: GetAgentByName :one
SELECT *
FROM agents
WHERE name = sqlc.arg(name);

-- name: ListAgents :many
SELECT *
FROM agents
ORDER BY name;

-- name: ListAgentSummaries :many
SELECT a.id,
(
        SELECT COUNT(*)
        FROM alerts al
        WHERE al.agent_id = a.id
            AND al.resolved_at IS NULL) AS open_alerts,
    EXISTS (
        SELECT 1
        FROM recovery_kits k
        WHERE k.agent_id = a.id
            AND k.downloaded_at IS NULL) AS recovery_kit_pending
FROM agents a;

-- name: UpdateAgentToken :execrows
UPDATE
    agents
SET token_hash = sqlc.arg(token_hash)
WHERE id = sqlc.arg(id);

-- name: UpdateAgentStatus :execrows
UPDATE
    agents
SET status = sqlc.arg(status),
    disabled_at = sqlc.narg(disabled_at)
WHERE id = sqlc.arg(id);

-- name: UpdateAgentEnrollmentReset :execrows
UPDATE
    agents
SET enrollment_reset_at = sqlc.arg(enrollment_reset_at)
WHERE id = sqlc.arg(id);

-- name: UpdateAgentEnroll :exec
UPDATE
    agents
SET public_key = sqlc.arg(public_key),
    key_fingerprint = sqlc.arg(key_fingerprint),
    status = 'enrolled',
    enrolled_at = sqlc.arg(now),
    enrollment_reset_at = NULL,
    sealed_credentials = NULL,
    hostname = sqlc.arg(hostname),
    agent_version = sqlc.arg(agent_version),
    last_sync_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: UpdateAgentSeen :exec
UPDATE
    agents
SET hostname = sqlc.arg(hostname),
    agent_version = sqlc.arg(agent_version),
    last_sync_at = sqlc.arg(last_sync_at)
WHERE id = sqlc.arg(id);

-- name: UpdateAgentConfig :exec
UPDATE
    agents
SET config_json = sqlc.arg(config_json),
    config_hash = sqlc.arg(config_hash),
    config_changed_at = sqlc.arg(config_changed_at)
WHERE id = sqlc.arg(id);

-- name: ClearAgentSealedCredentials :exec
UPDATE
    agents
SET sealed_credentials = NULL
WHERE id = sqlc.arg(id);

-- name: UpdateAgentProvisioned :execrows
UPDATE
    agents
SET sealed_credentials = sqlc.arg(sealed_credentials),
    credentials_version = sqlc.arg(credentials_version),
    status = 'ready',
    ready_at = sqlc.arg(ready_at)
WHERE id = sqlc.arg(id)
    AND status = 'enrolled';

-- name: ListAgentsByStatus :many
SELECT *
FROM agents
WHERE status = sqlc.arg(status)
ORDER BY name;

-- name: DeleteAgent :execrows
DELETE FROM agents
WHERE id = sqlc.arg(id)
    AND status = 'disabled';

