-- name: CreateSession :exec
INSERT INTO sessions (token_hash, created_at, expires_at, user_agent) VALUES (?, ?, ?, ?);

-- name: GetSession :one
SELECT token_hash, created_at, expires_at, user_agent FROM sessions
WHERE token_hash = ? AND expires_at > ?;

-- name: ExtendSession :exec
UPDATE sessions SET expires_at = ? WHERE token_hash = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteAllSessions :exec
DELETE FROM sessions;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE expires_at <= ?;

-- name: CreateAPIToken :one
INSERT INTO api_tokens (name, token_hash, prefix, created_at) VALUES (?, ?, ?, ?)
RETURNING id, name, prefix, created_at, last_used_at;

-- name: GetAPITokenByHash :one
SELECT id, name, prefix, created_at, last_used_at FROM api_tokens WHERE token_hash = ?;

-- name: TouchAPIToken :exec
UPDATE api_tokens SET last_used_at = ? WHERE id = ?;

-- name: ListAPITokens :many
SELECT id, name, prefix, created_at, last_used_at FROM api_tokens ORDER BY id;

-- name: DeleteAPIToken :execrows
DELETE FROM api_tokens WHERE id = ?;
