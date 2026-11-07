-- Schéma initial de Fret.
-- Horodatages : secondes Unix (INTEGER), en UTC.

-- Envoi : un lot de liens expédiés ensemble.
CREATE TABLE packages (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL,
    dest_dir     TEXT    NOT NULL,                      -- entrepôt
    priority     TEXT    NOT NULL DEFAULT 'standard'
                 CHECK (priority IN ('express', 'standard', 'night')),
    password     TEXT    NOT NULL DEFAULT '',           -- mot de passe des archives
    position     INTEGER NOT NULL DEFAULT 0,            -- ordre au quai
    created_at   INTEGER NOT NULL
);

-- Colis : un fichier à télécharger. Son id s'affiche « FR-0042 ».
CREATE TABLE files (
    id            INTEGER PRIMARY KEY,
    package_id    INTEGER NOT NULL REFERENCES packages (id) ON DELETE CASCADE,
    url           TEXT    NOT NULL,                     -- lien d'origine
    name          TEXT    NOT NULL DEFAULT '',
    size          INTEGER NOT NULL DEFAULT -1,          -- -1 : inconnue
    received      INTEGER NOT NULL DEFAULT 0,           -- octets reçus
    hoster        TEXT    NOT NULL DEFAULT '',          -- transporteur
    debrid        TEXT    NOT NULL DEFAULT '',          -- transitaire utilisé
    status        TEXT    NOT NULL DEFAULT 'queued',
    error         TEXT    NOT NULL DEFAULT '',
    checksum      TEXT    NOT NULL DEFAULT '',          -- « algo:hex » attendu
    resolved_url  TEXT    NOT NULL DEFAULT '',
    attempts      INTEGER NOT NULL DEFAULT 0,
    wait_until    INTEGER NOT NULL DEFAULT 0,           -- fin de l'attente en douane
    position      INTEGER NOT NULL DEFAULT 0,           -- ordre dans l'envoi
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);
CREATE INDEX files_package ON files (package_id, position);
CREATE INDEX files_status ON files (status);

-- Segment : une plage d'octets téléchargée en parallèle.
CREATE TABLE segments (
    file_id   INTEGER NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    idx       INTEGER NOT NULL,
    start     INTEGER NOT NULL,
    end       INTEGER NOT NULL,                         -- inclus
    received  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (file_id, idx)
) WITHOUT ROWID;

-- Historique de suivi d'un colis.
CREATE TABLE file_events (
    id         INTEGER PRIMARY KEY,
    file_id    INTEGER NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    status     TEXT    NOT NULL,
    message    TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX file_events_file ON file_events (file_id, id);

-- Compte chez un transporteur ou un transitaire. Identifiants chiffrés (AES-GCM).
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

-- Réglages modifiables depuis l'interface (valeur JSON).
CREATE TABLE settings (
    key        TEXT    PRIMARY KEY,
    value      TEXT    NOT NULL,
    updated_at INTEGER NOT NULL
) WITHOUT ROWID;

-- Sessions du navigateur. Seul le hash SHA-256 du jeton est stocké.
CREATE TABLE sessions (
    token_hash BLOB    PRIMARY KEY,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL,
    user_agent TEXT    NOT NULL DEFAULT ''
) WITHOUT ROWID;
CREATE INDEX sessions_expires ON sessions (expires_at);

-- Jetons d'API (CLI, scripts). Seul le hash SHA-256 est stocké.
CREATE TABLE api_tokens (
    id           INTEGER PRIMARY KEY,
    name         TEXT    NOT NULL,
    token_hash   BLOB    NOT NULL UNIQUE,
    prefix       TEXT    NOT NULL,                      -- début du jeton, pour le reconnaître
    created_at   INTEGER NOT NULL,
    last_used_at INTEGER NOT NULL DEFAULT 0
);
