package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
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
		`INSERT INTO entities (id, type, title, body, properties, metadata, version, locked, created_at, updated_at)
		 VALUES ('e1', 'note', 'Apartment Lease', 'Signed with landlord in Lisbon', '{}', '{}', 1, 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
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
	d := openOldVersion(t, dbPath, 2)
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

	d, err := db.Open(dbPath)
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

func openOldVersion(t *testing.T, path string, version int) *sql.DB {
	t.Helper()
	schema, err := os.ReadFile(fmt.Sprintf("testdata/schema-v%d.sql", version))
	if err != nil {
		t.Fatal(err)
	}
	d, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	if _, err := d.Exec(string(schema)); err != nil {
		t.Fatalf("version %d schema: %v", version, err)
	}
	if _, err := d.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		t.Fatal(err)
	}
	return d
}

func schemaOf(t *testing.T, d *sql.DB) []string {
	t.Helper()
	rows, err := d.Query(`SELECT type, name, tbl_name FROM sqlite_master WHERE name NOT LIKE 'sqlite_%' AND name NOT LIKE '%fts_%' AND name NOT LIKE '%trgm_%'`)
	if err != nil {
		t.Fatal(err)
	}
	type obj struct{ typ, name, table string }
	var objs []obj
	for rows.Next() {
		var o obj
		if err := rows.Scan(&o.typ, &o.name, &o.table); err != nil {
			t.Fatal(err)
		}
		objs = append(objs, o)
	}
	rows.Close()
	var out []string
	for _, o := range objs {
		out = append(out, o.typ+" "+o.name+" on "+o.table)
		if o.typ != "table" {
			continue
		}
		cols, err := d.Query(`SELECT name, type, "notnull", COALESCE(dflt_value, ''), pk FROM pragma_table_info(?)`, o.name)
		if err != nil {
			t.Fatal(err)
		}
		for cols.Next() {
			var name, typ, dflt string
			var notNull, pk int
			if err := cols.Scan(&name, &typ, &notNull, &dflt, &pk); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("  %s.%s %s notnull=%d default=%s pk=%d", o.name, name, typ, notNull, dflt, pk))
		}
		cols.Close()
	}
	slices.Sort(out)
	return out
}

func TestUpgradedDatabaseMatchesANewOne(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.db")
	old := openOldVersion(t, oldPath, 2)
	for _, q := range []string{
		`INSERT INTO account (id, username, display_name, password_hash, created_at, updated_at) VALUES (1, 'owner', 'Owner', 'x', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO sessions (id, token_hash, created_at, expires_at, last_seen_at, unlocked_until) VALUES ('s1', x'01', '2026-01-01T00:00:00Z', '2099-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z')`,
		`INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at, seq) VALUES ('f1', 'file_folder', 'Trips', '{}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 1)`,
		`INSERT INTO entities (id, type, title, properties, metadata, parent_id, created_at, updated_at, seq) VALUES ('n1', 'file', 'map.pdf', '{}', '{}', 'f1', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 2)`,
		`INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at, seq) VALUES ('c1', 'file_folder', 'One', '{}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 3)`,
		`INSERT INTO entities (id, type, title, properties, metadata, parent_id, created_at, updated_at, seq) VALUES ('c2', 'file_folder', 'Two', '{}', '{}', 'c1', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 4)`,
		`UPDATE entities SET parent_id = 'c2' WHERE id = 'c1'`,
		`INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at, seq) VALUES ('t1', 'track', 'Song', '{"file":"n1"}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', 5)`,
		`INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at, seq) VALUES ('t2', 'track', 'Song', '{"file":"n1"}', '{}', '2026-01-02T00:00:00Z', '2026-01-02T00:00:00Z', 6)`,
		`INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at, seq) VALUES ('p1', 'playlist', 'Mix', '{}', '{}', '2026-01-03T00:00:00Z', '2026-01-03T00:00:00Z', 7)`,
		`INSERT INTO relations (id, source_id, target_id, type, position, created_at) VALUES ('r1', 'p1', 't2', 'in_playlist', 0, '2026-01-03T00:00:00Z')`,
	} {
		if _, err := old.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q[:40], err)
		}
	}
	old.Close()

	upgraded, err := db.Open(oldPath)
	if err != nil {
		t.Fatalf("upgrade a version 2 database: %v", err)
	}
	defer upgraded.Close()
	fresh, err := db.Open(filepath.Join(dir, "new.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()

	got, want := schemaOf(t, upgraded), schemaOf(t, fresh)
	if !slices.Equal(got, want) {
		t.Fatalf("upgraded schema differs from a new one:\nupgraded:\n%s\nnew:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	var user, parent string
	if err := upgraded.QueryRowContext(ctx, `SELECT username FROM account`).Scan(&user); err != nil || user != "owner" {
		t.Fatalf("account lost in the upgrade: %q %v", user, err)
	}
	if err := upgraded.QueryRowContext(ctx, `SELECT parent_id FROM entities WHERE id = 'n1'`).Scan(&parent); err != nil || parent != "f1" {
		t.Fatalf("file lost its folder in the upgrade: %q %v", parent, err)
	}
	var stuck int
	if err := upgraded.QueryRowContext(ctx, `SELECT count(*) FROM entities WHERE id IN ('c1', 'c2') AND parent_id IS NOT NULL`).Scan(&stuck); err != nil || stuck != 0 {
		t.Fatalf("%d folders still in a cycle after the upgrade: %v", stuck, err)
	}
	var tracks int
	var inPlaylist string
	if err := upgraded.QueryRowContext(ctx, `SELECT count(*) FROM entities WHERE type = 'track' AND deleted_at IS NULL`).Scan(&tracks); err != nil || tracks != 1 {
		t.Fatalf("%d live tracks for one file after the upgrade: %v", tracks, err)
	}
	if err := upgraded.QueryRowContext(ctx, `SELECT target_id FROM relations WHERE source_id = 'p1'`).Scan(&inPlaylist); err != nil || inPlaylist != "t1" {
		t.Fatalf("the playlist lost its track: %q %v", inPlaylist, err)
	}
}

func TestVersion4DatabaseFindsBooksByAuthorAfterUpgrade(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openOldVersion(t, path, 4)
	for _, q := range []string{
		`INSERT INTO entities (id, type, title, body, properties, metadata, created_at, updated_at) VALUES
			('01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'book', 'Mort', '', '{"status":"want"}', '{"authors":["Terry Pratchett"],"year":1987}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			('01a23d00-e877-72df-856d-3d3fc4189cb9', 'series', 'Discworld', '', '{"kind":"book"}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO relations (id, source_id, target_id, type, position, label, created_at) VALUES
			('r1', '01a23d00-e877-72df-856d-3d3fc4189cb9', '01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'in_series', 4, '4', '2026-01-01T00:00:00Z')`,
		`INSERT INTO entities_fts (entity_id, title, body, doc_text) VALUES
			('01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'Mort', '', ''), ('01a23d00-e877-72df-856d-3d3fc4189cb9', 'Discworld', '', '')`,
		`INSERT INTO entities_trgm (entity_id, title) VALUES ('01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'Mort')`,
	} {
		if _, err := old.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.40s: %v", q, err)
		}
	}
	old.Close()

	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("upgrade a version 4 database: %v", err)
	}
	defer d.Close()
	q := store.New(d, nil).Q()
	for _, query := range []string{"pratchett", "discworld", "prachett"} {
		hits, err := q.SearchEntities(ctx, query, []string{"book"}, false, 10)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) != 1 || hits[0].Title != "Mort" {
			t.Fatalf("%q after the upgrade: %+v", query, hits)
		}
	}
}

func TestUpgradeDropsPairedComputersAndKeepsTheRest(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openOldVersion(t, path, 4)
	for _, q := range []string{
		`INSERT INTO entities (id, type, title, body, properties, metadata, created_at, updated_at) VALUES
			('n1', 'note', 'Turn off allow_computers', 'computer', '{}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO devices (id, name, platform, version, token_hash, last_seen, created_at) VALUES
			('d1', 'laptop', 'linux', '0.5.0', x'01', '2026-01-02T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO settings (key, value_json, updated_at) VALUES
			('allow_computers', 'true', '2026-01-01T00:00:00Z'),
			('allow_ai_updates', 'true', '2026-01-01T00:00:00Z'),
			('currency', '"EUR"', '2026-01-01T00:00:00Z')`,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, created_at) VALUES
			('computer', NULL, 'client', 'c1', 'Claude', 'ran', '{"type":"computer","title":"ls","computer":"laptop","method":"shell","outcome":"exit code 0"}', '2026-01-03T00:00:00Z'),
			('allow-computers', NULL, 'user', 'owner', 'owner', 'updated', '{"type":"settings","title":"Can use my computers","setting":"allow_computers","before":null,"after":true}', '2026-01-02T00:00:00Z'),
			('currency', NULL, 'user', 'owner', 'owner', 'updated', '{"type":"settings","title":"Currency","setting":"currency","before":null,"after":"EUR"}', '2026-01-01T00:00:00Z'),
			('note', 'n1', 'user', 'owner', 'owner', 'created', '{"type":"note","title":"Turn off allow_computers"}', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := old.ExecContext(ctx, q); err != nil {
			t.Fatalf("%.40s: %v", q, err)
		}
	}
	old.Close()

	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("upgrade a version 4 database: %v", err)
	}
	defer d.Close()
	for _, c := range []struct{ what, query, want string }{
		{"tables of paired computers", `SELECT count(*) FROM sqlite_master WHERE name = 'devices'`, "0"},
		{"settings", `SELECT group_concat(key || '=' || value_json, ' ') FROM (SELECT * FROM settings ORDER BY key)`, `allow_ai_updates=true currency="EUR"`},
		{"activity", `SELECT group_concat(id, ' ') FROM (SELECT id FROM activity ORDER BY id)`, "currency note"},
		{"notes", `SELECT group_concat(title || ': ' || body, ' ') FROM entities`, "Turn off allow_computers: computer"},
	} {
		var got string
		if err := d.QueryRowContext(ctx, c.query).Scan(&got); err != nil {
			t.Fatalf("%s: %v", c.what, err)
		}
		if got != c.want {
			t.Errorf("%s after the upgrade: %s, want %s", c.what, got, c.want)
		}
	}
}
