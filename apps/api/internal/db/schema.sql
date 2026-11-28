CREATE TABLE IF NOT EXISTS account (
    id                  INTEGER PRIMARY KEY CHECK (id = 1),
    username            TEXT NOT NULL UNIQUE,
    display_name        TEXT NOT NULL DEFAULT '',
    password_hash       TEXT NOT NULL,
    totp_secret         TEXT NOT NULL DEFAULT '',
    totp_enabled_at     TEXT,
    totp_last_step      INTEGER NOT NULL DEFAULT 0,
    recovery_codes_json TEXT NOT NULL DEFAULT '[]',
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS account_links (
    id         TEXT PRIMARY KEY,
    purpose    TEXT NOT NULL CHECK (purpose IN ('setup', 'password_reset')),
    token_hash BLOB NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    used_at    TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
    id             TEXT PRIMARY KEY,
    token_hash     BLOB NOT NULL UNIQUE,
    user_agent     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    expires_at     TEXT NOT NULL,
    last_seen_at   TEXT NOT NULL,
    revoked_at     TEXT,
    unlocked_until TEXT
);

CREATE TABLE IF NOT EXISTS login_challenges (
    token_hash BLOB PRIMARY KEY,
    expires_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS locked_pin (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    hash          TEXT NOT NULL,
    failures      INTEGER NOT NULL DEFAULT 0,
    blocked_until TEXT,
    updated_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS locked_devices (
    token_hash BLOB PRIMARY KEY,
    name       TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    used_at    TEXT
);

CREATE TABLE IF NOT EXISTS oauth_clients (
    id                 TEXT PRIMARY KEY,
    name               TEXT NOT NULL,
    redirect_uris_json TEXT NOT NULL,
    created_at         TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS oauth_grants (
    id             TEXT PRIMARY KEY,
    client_id      TEXT NOT NULL,
    client_name    TEXT NOT NULL,
    scope          TEXT NOT NULL CHECK (scope IN ('read', 'write')),
    redirect_uri   TEXT NOT NULL,
    code_hash      BLOB UNIQUE,
    code_challenge TEXT NOT NULL,
    code_expires   TEXT,
    refresh_hash   BLOB UNIQUE,
    created_at     TEXT NOT NULL,
    last_used_at   TEXT,
    revoked_at     TEXT
);

CREATE TABLE IF NOT EXISTS api_tokens (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    token_hash   BLOB NOT NULL UNIQUE,
    scope        TEXT NOT NULL CHECK (scope IN ('read', 'write')),
    grant_id     TEXT REFERENCES oauth_grants(id) ON DELETE CASCADE,
    created_at   TEXT NOT NULL,
    last_used_at TEXT,
    expires_at   TEXT,
    revoked_at   TEXT
);

CREATE TABLE IF NOT EXISTS entities (
    id                  TEXT PRIMARY KEY,
    type                TEXT NOT NULL,
    title               TEXT NOT NULL DEFAULT '',
    body                TEXT,
    properties          TEXT NOT NULL DEFAULT '{}',
    metadata            TEXT NOT NULL DEFAULT '{}',
    metadata_source     TEXT,
    metadata_fetched_at TEXT,
    parent_id           TEXT REFERENCES entities(id) ON DELETE SET NULL,
    version             INTEGER NOT NULL DEFAULT 1,
    locked              INTEGER NOT NULL DEFAULT 0,
    created_at          TEXT NOT NULL,
    updated_at          TEXT NOT NULL,
    deleted_at          TEXT,
    seq                 INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_entities_type ON entities(type, updated_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_parent ON entities(parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_seq ON entities(seq);
CREATE INDEX IF NOT EXISTS idx_entities_file_hash ON entities(json_extract(metadata, '$.sha256')) WHERE type = 'file';

CREATE TABLE IF NOT EXISTS file_texts (
    entity_id  TEXT PRIMARY KEY REFERENCES entities(id) ON DELETE CASCADE,
    text       TEXT NOT NULL,
    indexed_at TEXT NOT NULL
);

CREATE VIRTUAL TABLE IF NOT EXISTS entities_fts USING fts5(
    entity_id UNINDEXED,
    title,
    body,
    doc_text,
    tokenize='porter unicode61'
);

CREATE VIRTUAL TABLE IF NOT EXISTS entities_trgm USING fts5(
    entity_id UNINDEXED,
    title,
    tokenize='trigram'
);

CREATE TABLE IF NOT EXISTS relations (
    id         TEXT PRIMARY KEY,
    source_id  TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    target_id  TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    type       TEXT NOT NULL,
    position   REAL,
    label      TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    UNIQUE(source_id, target_id, type)
);

CREATE INDEX IF NOT EXISTS idx_relations_source ON relations(source_id, type);
CREATE INDEX IF NOT EXISTS idx_relations_target ON relations(target_id, type);

CREATE TABLE IF NOT EXISTS tags (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL COLLATE NOCASE UNIQUE,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS entity_tags (
    entity_id  TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    tag_id     TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (entity_id, tag_id)
);

CREATE INDEX IF NOT EXISTS idx_entity_tags_tag ON entity_tags(tag_id);

CREATE TABLE IF NOT EXISTS external_ids (
    entity_id   TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    provider    TEXT NOT NULL,
    external_id TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    PRIMARY KEY (entity_id, provider),
    UNIQUE (provider, external_id)
);

CREATE TABLE IF NOT EXISTS article_copies (
    entity_id  TEXT PRIMARY KEY REFERENCES entities(id) ON DELETE CASCADE,
    html       TEXT NOT NULL,
    fetched_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS activity (
    id           TEXT PRIMARY KEY,
    entity_id    TEXT REFERENCES entities(id) ON DELETE SET NULL,
    actor_kind   TEXT NOT NULL,
    actor_id     TEXT NOT NULL,
    actor_label  TEXT NOT NULL DEFAULT '',
    action       TEXT NOT NULL,
    changes_json TEXT NOT NULL DEFAULT '{}',
    undone_at    TEXT,
    created_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_activity_time ON activity(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_activity_entity ON activity(entity_id, created_at DESC);

CREATE TABLE IF NOT EXISTS uploads (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL,
    mime         TEXT NOT NULL,
    size         INTEGER NOT NULL,
    chunk_size   INTEGER NOT NULL,
    folder_id    TEXT,
    key          TEXT NOT NULL,
    store_upload TEXT NOT NULL,
    parts_json   TEXT NOT NULL DEFAULT '{}',
    created_at   TEXT NOT NULL,
    expires_at   TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_uploads_expiry ON uploads(expires_at);

CREATE TABLE IF NOT EXISTS notifications (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    entity_id  TEXT,
    created_at TEXT NOT NULL,
    read_at    TEXT,
    pushed_at  TEXT
);

CREATE INDEX IF NOT EXISTS idx_notifications_time ON notifications(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_notifications_unsent ON notifications(created_at) WHERE read_at IS NULL AND pushed_at IS NULL;

CREATE TABLE IF NOT EXISTS push_devices (
    token        TEXT PRIMARY KEY,
    session_id   TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    name         TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS devices (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    platform   TEXT NOT NULL DEFAULT '',
    version    TEXT NOT NULL DEFAULT '',
    token_hash BLOB NOT NULL UNIQUE,
    last_seen  TEXT NOT NULL,
    removed_at TEXT,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS meta_seq (
    id  INTEGER PRIMARY KEY CHECK (id = 1),
    val INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO meta_seq (id, val) VALUES (1, 0);
