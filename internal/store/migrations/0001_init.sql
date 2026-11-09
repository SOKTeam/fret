-- Initial Fret schema.
-- Timestamps: Unix seconds (INTEGER), UTC.

-- Package (shipment): a batch of links sent together.
CREATE TABLE packages (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL,
    dest_dir     TEXT    NOT NULL,                      -- warehouse subfolder
    priority     TEXT    NOT NULL DEFAULT 'standard'
                 CHECK (priority IN ('express', 'standard', 'night')),
    password     TEXT    NOT NULL DEFAULT '',           -- password of protected links and archives
    position     INTEGER NOT NULL DEFAULT 0,            -- order in the queue
    created_at   INTEGER NOT NULL
);

-- File (parcel): a file to download. Its id is displayed as "FR-0042".
CREATE TABLE files (
    id            INTEGER PRIMARY KEY,
    package_id    INTEGER NOT NULL REFERENCES packages (id) ON DELETE CASCADE,
    url           TEXT    NOT NULL,                     -- original link
    name          TEXT    NOT NULL DEFAULT '',
    size          INTEGER NOT NULL DEFAULT -1,          -- -1: unknown
    received      INTEGER NOT NULL DEFAULT 0,           -- bytes received
    hoster        TEXT    NOT NULL DEFAULT '',          -- carrier (hoster)
    debrid        TEXT    NOT NULL DEFAULT '',          -- forwarder used
    status        TEXT    NOT NULL DEFAULT 'queued',
    error         TEXT    NOT NULL DEFAULT '',
    checksum      TEXT    NOT NULL DEFAULT '',          -- expected "algo:hex"
    resolved_url  TEXT    NOT NULL DEFAULT '',
    attempts      INTEGER NOT NULL DEFAULT 0,
    wait_until    INTEGER NOT NULL DEFAULT 0,           -- end of the customs wait
    position      INTEGER NOT NULL DEFAULT 0,           -- order in the package
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);
CREATE INDEX files_package ON files (package_id, position);
CREATE INDEX files_status ON files (status);

-- Segment: a byte range downloaded in parallel.
CREATE TABLE segments (
    file_id   INTEGER NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    idx       INTEGER NOT NULL,
    start     INTEGER NOT NULL,
    end       INTEGER NOT NULL,                         -- inclusive
    received  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (file_id, idx)
) WITHOUT ROWID;

-- Tracking history of a file.
CREATE TABLE file_events (
    id         INTEGER PRIMARY KEY,
    file_id    INTEGER NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    status     TEXT    NOT NULL,
    message    TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX file_events_file ON file_events (file_id, id);

-- Account with a carrier (hoster) or forwarder (debrid). Encrypted credentials (AES-GCM).
CREATE TABLE accounts (
    id          INTEGER PRIMARY KEY,
    kind        TEXT    NOT NULL CHECK (kind IN ('hoster', 'debrid')),
    plugin      TEXT    NOT NULL,
    label       TEXT    NOT NULL DEFAULT '',
    credentials BLOB    NOT NULL,
    enabled     INTEGER NOT NULL DEFAULT 1,
    status      TEXT    NOT NULL DEFAULT 'unknown',
    quota_left  INTEGER NOT NULL DEFAULT -1,
    expires_at  INTEGER NOT NULL DEFAULT 0,
    checked_at  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
);

-- Settings editable from the UI (JSON value).
CREATE TABLE settings (
    key        TEXT    PRIMARY KEY,
    value      TEXT    NOT NULL,
    updated_at INTEGER NOT NULL
) WITHOUT ROWID;

-- Browser sessions. Only the SHA-256 hash of the token is stored.
CREATE TABLE sessions (
    token_hash BLOB    PRIMARY KEY,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    user_agent TEXT    NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE INDEX sessions_expires ON sessions (expires_at);

-- API tokens (CLI, scripts). Only the SHA-256 hash is stored.
CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL,
    token_hash   BLOB    NOT NULL UNIQUE,
    prefix       TEXT    NOT NULL,                      -- start of the token, to recognise it
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL DEFAULT 0
);
