-- Note: keep this file ASCII-only, sqlc miscomputes query offsets with multi-byte characters.
-- ---------- Packages (shipments) ----------

-- name: CreatePackage :one
INSERT INTO packages (name, dest_dir, priority, password, held, source, position, created_at)
VALUES (?, ?, ?, ?, ?, ?, (SELECT COALESCE(MAX(position), 0) + 1 FROM packages), ?)
RETURNING *;

-- name: SetPackageHeld :exec
UPDATE packages SET held = ? WHERE id = ?;

-- name: SetPackagePassword :exec
UPDATE packages SET password = ? WHERE id = ?;

-- name: ListUnpackCandidates :many
-- Packages with delivered files not yet unpacked and without unpack error.
SELECT DISTINCT package_id FROM files
WHERE status = 'finished' AND unpacked = 0 AND unpack_error = '';

-- name: GetPackage :one
SELECT * FROM packages WHERE id = ?;

-- name: ListPackages :many
SELECT * FROM packages ORDER BY position, id;

-- name: UpdatePackage :exec
UPDATE packages SET name = ?, priority = ? WHERE id = ?;

-- name: SetPackagePosition :exec
UPDATE packages SET position = ? WHERE id = ?;

-- name: DeletePackage :exec
DELETE FROM packages WHERE id = ?;

-- ---------- Files (parcels) ----------

-- name: CreateFile :one
INSERT INTO files (package_id, url, name, subdir, status, error, position, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetFile :one
SELECT * FROM files WHERE id = ?;

-- name: ListFiles :many
SELECT * FROM files ORDER BY package_id, position, id;

-- name: ListPackageFiles :many
SELECT * FROM files WHERE package_id = ? ORDER BY position, id;

-- name: ListFilesByStatus :many
SELECT * FROM files WHERE status IN (sqlc.slice('statuses')) ORDER BY id;

-- name: NextQueuedFiles :many
-- Next departures: package priority (express, standard, night), then queue order, then order in package.
SELECT f.* FROM files f
JOIN packages p ON p.id = f.package_id
WHERE f.status = 'queued' AND p.held = 0
  AND (p.priority != 'night' OR sqlc.arg(allow_night) = 1)
ORDER BY CASE p.priority WHEN 'express' THEN 0 WHEN 'standard' THEN 1 ELSE 2 END,
         p.position, f.position, f.id
LIMIT sqlc.arg(max_files);

-- name: FindActiveFileByURL :one
-- Same link already queued or delivered (excluding duplicates and returns): duplicate detection on add.
SELECT id FROM files
WHERE url = ? AND status NOT IN ('duplicate', 'offline', 'corrupted')
ORDER BY id LIMIT 1;

-- name: SetFileStatus :exec
UPDATE files SET status = ?, error = ?, attempts = ?, wait_until = ?, updated_at = ? WHERE id = ?;

-- name: SetFileInfo :exec
UPDATE files SET name = ?, size = ?, hoster = ?, debrid = ?, resolved_url = ?, updated_at = ? WHERE id = ?;

-- name: SetFileReceived :exec
UPDATE files SET received = ?, updated_at = ? WHERE id = ?;

-- name: ReleaseDueRetries :many
-- Retries and imposed waits (customs) whose delay has elapsed go back to the queue.
UPDATE files SET status = 'queued', updated_at = ?
WHERE status IN ('retrying', 'waiting') AND wait_until <= ?
RETURNING id;

-- name: DeleteFile :exec
DELETE FROM files WHERE id = ?;

-- ---------- Segments ----------

-- name: ListSegments :many
SELECT * FROM segments WHERE file_id = ? ORDER BY idx;

-- name: DeleteSegments :exec
DELETE FROM segments WHERE file_id = ?;

-- name: InsertSegment :exec
INSERT INTO segments (file_id, idx, start, end, received) VALUES (?, ?, ?, ?, ?);

-- name: SetSegmentReceived :exec
UPDATE segments SET received = ? WHERE file_id = ? AND idx = ?;

-- ---------- Tracking history ----------

-- name: AddFileEvent :exec
INSERT INTO file_events (file_id, status, message, code, args, created_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: ListFileEvents :many
SELECT * FROM file_events WHERE file_id = ? ORDER BY id;

-- ---------- Unpacking ----------

-- name: SetFileUnpack :exec
UPDATE files SET unpacked = ?, unpack_error = ?, updated_at = ? WHERE id = ?;

-- name: ClearPackageUnpackErrors :exec
UPDATE files SET unpack_error = '' WHERE package_id = ? AND unpacked = 0;
