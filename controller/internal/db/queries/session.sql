-- name: GetSessionByTokenHash :one
SELECT id,
    token_hash,
    user_agent,
    ip_address,
    expires_at,
    created_at
FROM sessions
WHERE token_hash = sqlc.arg(token_hash)
    AND expires_at > sqlc.arg(now);

-- name: CreateSession :exec
INSERT INTO sessions(id, token_hash, expires_at, ip_address, user_agent)
    VALUES (sqlc.arg(id), sqlc.arg(token_hash), sqlc.arg(expires_at), sqlc.arg(ip_address), sqlc.arg(user_agent));

-- name: DeleteSessionByTokenHash :exec
DELETE FROM sessions
WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= sqlc.arg(now);

