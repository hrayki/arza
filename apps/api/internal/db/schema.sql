CREATE TABLE IF NOT EXISTS account (
    id                  INTEGER PRIMARY KEY CHECK (id = 1),
    username            TEXT NOT NULL UNIQUE,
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
    revoked_at     TEXT
);

CREATE TABLE IF NOT EXISTS login_challenges (
    token_hash BLOB PRIMARY KEY,
    expires_at TEXT NOT NULL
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
    deleted_at          TEXT
);

CREATE INDEX IF NOT EXISTS idx_entities_type ON entities(type, updated_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_recent ON entities(updated_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_parent ON entities(parent_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_deleted ON entities(deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_entities_file_hash ON entities(json_extract(metadata, '$.sha256')) WHERE type = 'file';
CREATE INDEX IF NOT EXISTS idx_entities_favourites ON entities(COALESCE(NULLIF(json_extract(metadata, '$.taken_at'), ''), created_at), id, parent_id)
	WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.kind') IN ('image', 'video') AND json_extract(properties, '$.favourite') = 1;
CREATE INDEX IF NOT EXISTS idx_entities_file_unread ON entities(json_extract(metadata, '$.index_after'))
    WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.indexed') IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_reminding ON entities(id)
    WHERE type = 'event' AND deleted_at IS NULL AND json_extract(properties, '$.remind_minutes_before') IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_entities_photos ON entities(COALESCE(NULLIF(json_extract(metadata, '$.taken_at'), ''), created_at), id, parent_id)
    WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.kind') IN ('image', 'video');
CREATE INDEX IF NOT EXISTS idx_entities_files_added ON entities(id)
    WHERE type = 'file' AND deleted_at IS NULL AND COALESCE(json_extract(metadata, '$.kind'), '') NOT IN ('image', 'video', 'audio');
CREATE INDEX IF NOT EXISTS idx_entities_episodes ON entities(parent_id, COALESCE(json_extract(properties, '$.season'), 0), COALESCE(json_extract(properties, '$.number'), 0), created_at,
    id, COALESCE(json_extract(properties, '$.done'), 0), COALESCE(json_extract(metadata, '$.aired'), '')) WHERE type = 'episode' AND deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_entities_track_file ON entities(json_extract(properties, '$.file')) WHERE type = 'track';

CREATE TABLE IF NOT EXISTS file_texts (
    entity_id TEXT PRIMARY KEY REFERENCES entities(id) ON DELETE CASCADE,
    text      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS search_rows (
    id        INTEGER PRIMARY KEY,
    entity_id TEXT NOT NULL UNIQUE REFERENCES entities(id) ON DELETE CASCADE
);

CREATE VIRTUAL TABLE IF NOT EXISTS entities_fts USING fts5(
    entity_id UNINDEXED,
    title,
    people,
    body,
    doc_text,
    tokenize='porter unicode61'
);

CREATE VIRTUAL TABLE IF NOT EXISTS entities_trgm USING fts5(
    entity_id UNINDEXED,
    title,
    people,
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

CREATE TABLE IF NOT EXISTS external_ids (
    entity_id   TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    provider    TEXT NOT NULL,
    external_id TEXT NOT NULL,
    PRIMARY KEY (entity_id, provider),
    UNIQUE (provider, external_id)
);

CREATE TABLE IF NOT EXISTS article_copies (
    entity_id TEXT PRIMARY KEY REFERENCES entities(id) ON DELETE CASCADE,
    html      TEXT NOT NULL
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
    expires_at   TEXT NOT NULL,
    file_id      TEXT
);

CREATE INDEX IF NOT EXISTS idx_uploads_expiry ON uploads(expires_at);

CREATE TABLE IF NOT EXISTS stray_blobs (
    key      TEXT PRIMARY KEY,
    found_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS notifications (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL,
    title      TEXT NOT NULL,
    body       TEXT NOT NULL DEFAULT '',
    entity_id  TEXT,
    created_at TEXT NOT NULL,
    read_at    TEXT,
    occasion   TEXT
);

CREATE INDEX IF NOT EXISTS idx_notifications_time ON notifications(created_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_occasion ON notifications(entity_id, occasion) WHERE occasion IS NOT NULL;

CREATE TABLE IF NOT EXISTS push_devices (
    token        TEXT PRIMARY KEY,
    session_id   TEXT NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    name         TEXT NOT NULL DEFAULT '',
    created_at   TEXT NOT NULL,
    last_seen_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
    key        TEXT PRIMARY KEY,
    value_json TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS music_listens (
    id         TEXT PRIMARY KEY,
    track_id   TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    played_at  TEXT NOT NULL,
    duration_s REAL NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_music_listens_track ON music_listens(track_id, played_at DESC);
CREATE INDEX IF NOT EXISTS idx_music_listens_time ON music_listens(played_at DESC);

CREATE TABLE IF NOT EXISTS file_links (
    token_hash  BLOB PRIMARY KEY,
    kind        TEXT NOT NULL CHECK (kind IN ('download', 'upload')),
    entity_id   TEXT,
    name        TEXT NOT NULL DEFAULT '',
    max_bytes   INTEGER NOT NULL DEFAULT 0,
    actor_kind  TEXT NOT NULL,
    actor_id    TEXT NOT NULL,
    actor_label TEXT NOT NULL,
    created_at  TEXT NOT NULL,
    expires_at  TEXT NOT NULL,
    used_at     TEXT
);

CREATE INDEX IF NOT EXISTS idx_file_links_expiry ON file_links(expires_at);
