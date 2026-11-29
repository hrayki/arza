package db_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/storage"
)

func TestSQLiteFTSAndSnapshotRestore(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "arza.db")

	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if _, err := d.ExecContext(ctx,
		`INSERT INTO entities (id, type, title, body, properties, metadata, version, locked, created_at, updated_at, seq)
		 VALUES ('e1', 'note', 'Apartment Lease', 'Signed with landlord in Lisbon', '{}', '{}', 1, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 1)`); err != nil {
		t.Fatalf("insert entity: %v", err)
	}
	if _, err := d.ExecContext(ctx,
		`INSERT INTO entities_fts (entity_id, title, body, doc_text) VALUES ('e1', 'Apartment Lease', 'Signed with landlord in Lisbon', 'monthly rent clause')`); err != nil {
		t.Fatalf("insert fts: %v", err)
	}
	if _, err := d.ExecContext(ctx,
		`INSERT INTO entities_trgm (entity_id, title) VALUES ('e1', 'Apartment Lease')`); err != nil {
		t.Fatalf("insert trgm: %v", err)
	}

	var hit string
	if err := d.QueryRowContext(ctx, `SELECT entity_id FROM entities_fts WHERE entities_fts MATCH 'landlord'`).Scan(&hit); err != nil || hit != "e1" {
		t.Fatalf("fts match failed: hit=%q err=%v", hit, err)
	}
	if err := d.QueryRowContext(ctx, `SELECT entity_id FROM entities_trgm WHERE entities_trgm MATCH 'partm'`).Scan(&hit); err != nil || hit != "e1" {
		t.Fatalf("trgm match failed: hit=%q err=%v", hit, err)
	}

	mgr, err := storage.New(dir, storage.S3Config{SnapshotPassphrase: "test-passphrase"})
	if err != nil {
		t.Fatalf("storage new: %v", err)
	}
	snapPath, err := mgr.WriteSnapshot(ctx, d, "pre-migrate")
	if err != nil {
		t.Fatalf("write snapshot: %v", err)
	}
	d.Close()

	restoredPath := filepath.Join(dir, "restored.db")
	if err := mgr.RestoreFromKey(ctx, snapPath, restoredPath); err != nil {
		t.Fatalf("restore snapshot: %v", err)
	}
	rd, err := db.Open(restoredPath)
	if err != nil {
		t.Fatalf("open restored: %v", err)
	}
	defer rd.Close()
	var title string
	if err := rd.QueryRowContext(ctx, `SELECT title FROM entities WHERE id = 'e1'`).Scan(&title); err != nil || title != "Apartment Lease" {
		t.Fatalf("restored entity mismatch: title=%q err=%v", title, err)
	}
}

func TestOldDatabaseOpensAndDropsWhatWasRemoved(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "arza.db")
	d, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	insert := func(id, typ, title string) {
		t.Helper()
		if _, err := d.ExecContext(ctx,
			`INSERT INTO entities (id, type, title, body, properties, metadata, version, locked, created_at, updated_at, seq)
			 VALUES (?, ?, ?, '', '{}', '{}', 1, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 1)`, id, typ, title); err != nil {
			t.Fatalf("insert %s: %v", typ, err)
		}
		if _, err := d.ExecContext(ctx, `INSERT INTO entities_fts (entity_id, title, body, doc_text) VALUES (?, ?, '', '')`, id, title); err != nil {
			t.Fatalf("index %s: %v", typ, err)
		}
	}
	insert("n1", "note", "Kept note")
	insert("r1", "recipe", "Lentil soup")
	insert("m1", "meal", "Lentil lunch")
	insert("a1", "activity", "Morning run")
	old := []string{
		`CREATE TABLE tags (id TEXT PRIMARY KEY, name TEXT NOT NULL, created_at TEXT NOT NULL)`,
		`CREATE TABLE entity_tags (entity_id TEXT NOT NULL REFERENCES entities(id) ON DELETE CASCADE, tag_id TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE, created_at TEXT NOT NULL, PRIMARY KEY (entity_id, tag_id))`,
		`INSERT INTO tags VALUES ('t1', 'work', '2026-01-01T00:00:00Z')`,
		`INSERT INTO entity_tags VALUES ('n1', 't1', '2026-01-01T00:00:00Z')`,
		`INSERT INTO relations (id, source_id, target_id, type, label, created_at) VALUES ('rel1', 'n1', 'r1', 'attached_to', '', '2026-01-01T00:00:00Z')`,
		`INSERT INTO settings (key, value_json, updated_at) VALUES ('calorie_target', '2000', '2026-01-01T00:00:00Z'), ('currency', '"EUR"', '2026-01-01T00:00:00Z')`,
		`PRAGMA user_version = 1`,
	}
	for _, q := range old {
		if _, err := d.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q[:30], err)
		}
	}
	d.Close()

	d, err = db.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen a version 1 database: %v", err)
	}
	defer d.Close()
	count := func(q string) int {
		t.Helper()
		var n int
		if err := d.QueryRowContext(ctx, q).Scan(&n); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		return n
	}
	if n := count(`SELECT count(*) FROM entities WHERE type = 'note'`); n != 1 {
		t.Fatalf("the note is gone: %d notes", n)
	}
	if n := count(`SELECT count(*) FROM entities WHERE type IN ('recipe', 'meal', 'food', 'activity')`); n != 0 {
		t.Fatalf("%d items of removed types are still there", n)
	}
	if n := count(`SELECT count(*) FROM entities_fts WHERE entities_fts MATCH 'lentil OR run'`); n != 0 {
		t.Fatalf("search still finds %d removed items", n)
	}
	if n := count(`SELECT count(*) FROM relations`); n != 0 {
		t.Fatalf("%d relations still point at removed items", n)
	}
	if n := count(`SELECT count(*) FROM sqlite_master WHERE name IN ('tags', 'entity_tags')`); n != 0 {
		t.Fatalf("the tag tables are still there")
	}
	if n := count(`SELECT count(*) FROM settings`); n != 1 {
		t.Fatalf("settings left: %d, want only currency", n)
	}
	if n := count(`PRAGMA user_version`); n != db.CurrentSchemaVersion {
		t.Fatalf("schema version %d, want %d", n, db.CurrentSchemaVersion)
	}
}
