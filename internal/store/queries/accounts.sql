-- Note: keep this file ASCII-only (sqlc offsets bug with multi-byte characters).

-- name: CreateAccount :one
INSERT INTO accounts (kind, plugin, label, credentials, enabled, status, created_at)
VALUES (?, ?, ?, ?, 1, 'unknown', ?)
RETURNING *;

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = ?;

-- name: ListAccounts :many
SELECT * FROM accounts ORDER BY kind, plugin, id;

-- name: UpdateAccountSettings :exec
UPDATE accounts SET label = ?, enabled = ?, credentials = ? WHERE id = ?;

-- name: SetAccountStatus :exec
UPDATE accounts SET status = ?, premium = ?, username = ?, detail = ?, error = ?, expires_at = ?, checked_at = ?
WHERE id = ?;

-- name: DeleteAccount :execrows
DELETE FROM accounts WHERE id = ?;
