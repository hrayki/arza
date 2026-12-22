package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaSQL string

const CurrentSchemaVersion = 8

const FTSPeople = `COALESCE((SELECT group_concat(v, ' ') FROM (SELECT DISTINCT trim(p.value) AS v FROM (
	SELECT value FROM json_each(e.metadata, '$.authors')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.directors')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.cast')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.developers')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.publishers')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.publisher')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.network')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.series')
	UNION ALL SELECT a.title FROM entities a
		WHERE a.id IN (json_extract(e.properties, '$.artist'), json_extract(e.properties, '$.album')) AND a.deleted_at IS NULL AND a.locked = 0
	UNION ALL SELECT s.title FROM relations r JOIN entities s ON s.id = r.source_id
		WHERE r.target_id = e.id AND r.type = 'in_series' AND s.deleted_at IS NULL AND s.locked = 0
) p WHERE typeof(p.value) = 'text' AND trim(p.value) != '')), '')`

var migrations = map[int]string{
	2: `
DELETE FROM entities_fts WHERE entity_id IN (SELECT id FROM entities WHERE type IN ('recipe', 'meal', 'food', 'activity'));
DELETE FROM entities_trgm WHERE entity_id IN (SELECT id FROM entities WHERE type IN ('recipe', 'meal', 'food', 'activity'));
DELETE FROM entities WHERE type IN ('recipe', 'meal', 'food', 'activity');
DELETE FROM settings WHERE key IN ('calorie_target', 'protein_target', 'hidden_ledgers', 'last_note_id',
	's3_endpoint', 's3_region', 's3_bucket', 's3_access_key_id', 's3_secret_key');
DROP TABLE IF EXISTS entity_tags;
DROP TABLE IF EXISTS tags;
DROP TABLE IF EXISTS locked_pin;
DROP TABLE IF EXISTS locked_devices;
`,
	3: `
UPDATE entities SET parent_id = NULL WHERE id IN (
	WITH RECURSIVE walk(start, id) AS (
		SELECT id, parent_id FROM entities WHERE parent_id IS NOT NULL
		UNION
		SELECT w.start, e.parent_id FROM walk w JOIN entities e ON e.id = w.id WHERE e.parent_id IS NOT NULL
	)
	SELECT start FROM walk WHERE id = start
);
DROP INDEX IF EXISTS idx_entities_seq;
ALTER TABLE entities DROP COLUMN seq;
DROP TABLE IF EXISTS meta_seq;
ALTER TABLE sessions DROP COLUMN unlocked_until;
ALTER TABLE account DROP COLUMN display_name;
CREATE INDEX IF NOT EXISTS idx_entities_deleted ON entities(deleted_at) WHERE deleted_at IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_entities_track_file ON entities(json_extract(properties, '$.file')) WHERE type = 'track';
CREATE TEMP TABLE dup_tracks AS
	SELECT t.id AS id, (
		SELECT o.id FROM entities o
		WHERE o.type = 'track' AND o.deleted_at IS NULL AND json_extract(o.properties, '$.file') = json_extract(t.properties, '$.file')
		ORDER BY o.created_at, o.id LIMIT 1
	) AS keep
	FROM entities t WHERE t.type = 'track' AND t.deleted_at IS NULL AND json_extract(t.properties, '$.file') IS NOT NULL;
DELETE FROM dup_tracks WHERE id = keep;
UPDATE OR IGNORE relations SET target_id = (SELECT keep FROM dup_tracks d WHERE d.id = relations.target_id)
	WHERE target_id IN (SELECT id FROM dup_tracks);
UPDATE entities SET deleted_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
	WHERE id IN (SELECT id FROM dup_tracks);
DELETE FROM entities_fts WHERE entity_id IN (SELECT id FROM dup_tracks);
DELETE FROM entities_trgm WHERE entity_id IN (SELECT id FROM dup_tracks);
DROP TABLE dup_tracks;
`,
	4: `
CREATE TABLE IF NOT EXISTS music_listens (
    id         TEXT PRIMARY KEY,
    track_id   TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE,
    played_at  TEXT NOT NULL,
    duration_s REAL NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_music_listens_track ON music_listens(track_id, played_at DESC);
CREATE INDEX IF NOT EXISTS idx_music_listens_time ON music_listens(played_at DESC);
CREATE INDEX IF NOT EXISTS idx_entities_file_dhash ON entities(json_extract(metadata, '$.dhash')) WHERE type = 'file' AND deleted_at IS NULL;
`,
	5: `
DROP TABLE IF EXISTS entities_fts;
DROP TABLE IF EXISTS entities_trgm;
CREATE VIRTUAL TABLE entities_fts USING fts5(entity_id UNINDEXED, title, people, body, doc_text, tokenize='porter unicode61');
CREATE VIRTUAL TABLE entities_trgm USING fts5(entity_id UNINDEXED, title, people, tokenize='trigram');
INSERT INTO entities_fts (entity_id, title, people, body, doc_text)
	SELECT e.id, e.title, ` + FTSPeople + `, COALESCE(e.body, ''), COALESCE(ft.text, '')
	FROM entities e LEFT JOIN file_texts ft ON ft.entity_id = e.id WHERE e.deleted_at IS NULL;
INSERT INTO entities_trgm (entity_id, title, people)
	SELECT entity_id, title, people FROM entities_fts WHERE title != '' OR people != '';
`,
	6: `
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
`,
	7: `
DROP TABLE IF EXISTS devices;
DELETE FROM settings WHERE key = 'allow_computers';
DELETE FROM activity WHERE json_extract(changes_json, '$.type') = 'computer' OR json_extract(changes_json, '$.setting') = 'allow_computers';
`,
	8: `
CREATE TEMP TABLE removed AS SELECT id FROM entities
	WHERE type IN ('money_account', 'transaction', 'budget', 'workout', 'routine', 'measurement', 'health_day');
DELETE FROM activity WHERE json_extract(changes_json, '$.target') IN (SELECT id FROM removed)
	OR json_extract(changes_json, '$.type') IN ('money_account', 'transaction', 'budget', 'workout', 'routine', 'measurement', 'health_day')
	OR json_extract(changes_json, '$.setting') IN ('currency', 'weight_unit');
DELETE FROM notifications WHERE entity_id IN (SELECT id FROM removed);
DELETE FROM entities_fts WHERE entity_id IN (SELECT id FROM removed);
DELETE FROM entities_trgm WHERE entity_id IN (SELECT id FROM removed);
DELETE FROM entities WHERE id IN (SELECT id FROM removed);
DROP TABLE removed;
DELETE FROM settings WHERE key IN ('currency', 'weight_unit');
UPDATE entities SET properties = json_remove(properties, '$.cost', '$.currency', '$.subscription') WHERE type = 'event';
`,
}

func openSQLite(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("mkdir db dir: %w", err)
		}
		if err := private(path); err != nil {
			return nil, err
		}
	}
	dsn := "file:" + path + "?_txlock=immediate&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	if path == ":memory:" {
		dsn = "file:arza_mem_" + url.QueryEscape(path) + "?mode=memory&cache=shared&_txlock=immediate&_pragma=foreign_keys(1)"
	}
	d, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	// Single connection prevents SQLITE_BUSY write contention across goroutines in pure-Go SQLite.
	d.SetMaxOpenConns(1)
	d.SetMaxIdleConns(1)
	if err := d.Ping(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func private(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(f.Chmod(0o600), f.Close())
}

func Open(path string) (*sql.DB, error) {
	d, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	if err := migrate(d); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

var ErrNewer = errors.New("this database was written by a newer version of Arza")

func OpenAsIs(path string) (*sql.DB, error) {
	d, err := openSQLite(path)
	if err != nil {
		return nil, err
	}
	ver, err := schemaVersion(d)
	if err == nil && ver != CurrentSchemaVersion {
		err = errors.New("the arza that is running is another version than this one. Restart it first")
	}
	if err != nil {
		return nil, errors.Join(err, d.Close())
	}
	return d, nil
}

func schemaVersion(d *sql.DB) (ver int, err error) {
	if err := d.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return 0, fmt.Errorf("read user_version: %w", err)
	}
	return ver, nil
}

func migrate(d *sql.DB) error {
	ver, err := schemaVersion(d)
	if err != nil {
		return err
	}
	if ver == 0 {
		if _, err := d.Exec(schemaSQL); err != nil {
			return fmt.Errorf("apply initial schema: %w", err)
		}
		if _, err := d.Exec(fmt.Sprintf("PRAGMA user_version = %d", CurrentSchemaVersion)); err != nil {
			return fmt.Errorf("set user_version: %w", err)
		}
		return nil
	}
	if ver > CurrentSchemaVersion {
		return fmt.Errorf("%w (its schema is version %d, and this Arza knows up to %d). Run that version or a newer one, or restore an older snapshot", ErrNewer, ver, CurrentSchemaVersion)
	}
	for v := ver + 1; v <= CurrentSchemaVersion; v++ {
		tx, err := d.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migrate to schema version %d: %w", v, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", v)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("set user_version: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

func Snapshot(ctx context.Context, d *sql.DB, dstPath string) error {
	partial := dstPath + ".partial"
	if err := vacuumInto(ctx, d, partial); err != nil {
		return errors.Join(err, os.Remove(partial))
	}
	return os.Rename(partial, dstPath)
}

func vacuumInto(ctx context.Context, d *sql.DB, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Chmod(0o600); err != nil {
		return err
	}
	if _, err := d.ExecContext(ctx, "VACUUM INTO '"+strings.ReplaceAll(path, "'", "''")+"'"); err != nil {
		return fmt.Errorf("vacuum into: %w", err)
	}
	return f.Sync()
}

func FoldWAL(ctx context.Context, path string) error {
	d, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return err
	}
	defer d.Close()
	var busy, frames, folded int
	if err := d.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &folded); err != nil {
		return err
	}
	if busy != 0 {
		return errors.New("something else is using this database")
	}
	return nil
}

func CheckIntegrity(ctx context.Context, path string) error {
	d, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return err
	}
	defer d.Close()
	var bytes int64
	if err := d.QueryRowContext(ctx, "SELECT page_count * page_size FROM pragma_page_count, pragma_page_size").Scan(&bytes); err != nil {
		return err
	}
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	if st.Size() != bytes || bytes == 0 {
		return fmt.Errorf("it is cut short: %d of %d bytes", st.Size(), bytes)
	}
	var res string
	if err := d.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return fmt.Errorf("sqlite integrity check failed: %s", res)
	}
	return nil
}
