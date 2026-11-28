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
