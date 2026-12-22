package db_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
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

	elsewhere := t.TempDir()
	other, err := storage.New(elsewhere, storage.S3Config{SnapshotPassphrase: "test-passphrase"})
	if err != nil {
		t.Fatalf("storage new: %v", err)
	}
	if _, err := other.Restore(ctx, snapPath); err != nil {
		t.Fatalf("restore snapshot: %v", err)
	}
	rd, err := db.Open(filepath.Join(elsewhere, "arza.db"))
	if err != nil {
		t.Fatalf("open restored: %v", err)
	}
	defer rd.Close()
	var title string
	if err := rd.QueryRowContext(ctx, `SELECT title FROM entities WHERE id = 'e1'`).Scan(&title); err != nil || title != "Apartment Lease" {
		t.Fatalf("restored entity mismatch: title=%q err=%v", title, err)
	}
}

func openRelease050(t *testing.T, path string) *sql.DB {
	t.Helper()
	schema, err := os.ReadFile("testdata/schema-v6.sql")
	if err != nil {
		t.Fatal(err)
	}
	d, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	d.SetMaxOpenConns(1)
	run(t, d, string(schema), "PRAGMA user_version = 6")
	return d
}

func run(t *testing.T, d *sql.DB, statements ...string) {
	t.Helper()
	for _, q := range statements {
		if _, err := d.Exec(q); err != nil {
			t.Fatalf("%.60s: %v", q, err)
		}
	}
}

func upgrade(t *testing.T, old *sql.DB, path string) *sql.DB {
	t.Helper()
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatalf("upgrade a database of 0.5.0: %v", err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

var spaces = regexp.MustCompile(`\s+`)

func schemaOf(t *testing.T, d *sql.DB) []string {
	t.Helper()
	const mine = `name NOT LIKE 'sqlite_%' AND name NOT LIKE '%fts_%' AND name NOT LIKE '%trgm_%'`
	out := rowsOf(t, d, `SELECT m.name, c.name, c.type, c."notnull", COALESCE(c.dflt_value, ''), c.pk FROM (SELECT name FROM sqlite_master WHERE type = 'table' AND `+mine+`) m, pragma_table_info(m.name) c`)
	for _, sql := range rowsOf(t, d, `SELECT sql FROM sqlite_master WHERE type != 'table' AND sql IS NOT NULL AND `+mine) {
		out = append(out, strings.ReplaceAll(spaces.ReplaceAllString(sql, " "), "IF NOT EXISTS ", ""))
	}
	slices.Sort(out)
	return out
}

func TestUpgradedDatabaseMatchesANewOne(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.db")
	upgraded := upgrade(t, openRelease050(t, path), path)
	fresh, err := db.Open(filepath.Join(dir, "new.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	got, want := schemaOf(t, upgraded), schemaOf(t, fresh)
	if !slices.Equal(got, want) {
		t.Fatalf("upgraded schema differs from a new one:\nupgraded:\n%s\nnew:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestAFailedUpgradeLeavesTheDatabaseAsItWas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old, `INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at) VALUES ('1', 'event', 'Broken', '{', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	old.Close()
	if d, err := db.Open(path); err == nil {
		d.Close()
		t.Fatal("a database with damaged items was upgraded without an error")
	}
	d, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if got := rowsOf(t, d, `PRAGMA user_version`); !slices.Equal(got, []string{"6"}) {
		t.Fatalf("Arza 0.5.0 can't open the database again: its schema says version %v", got)
	}
}

func TestDatabaseOlderThan050IsLeftAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old, `INSERT INTO settings (key, value_json, updated_at) VALUES ('theme', '"dark"', '2026-01-01T00:00:00Z')`, "PRAGMA user_version = 4")
	old.Close()
	if d, err := db.Open(path); err == nil || !strings.Contains(err.Error(), "Start Arza 0.5.0 on it once") {
		if d != nil {
			d.Close()
		}
		t.Fatalf("opening a database from before 0.5.0: %v", err)
	}
	d, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if got := rowsOf(t, d, `SELECT * FROM settings`); !slices.Equal(got, []string{`theme | "dark" | 2026-01-01T00:00:00Z`}) {
		t.Fatalf("a refused database changed: %q", got)
	}
}

func TestUpgradeStoresEveryTimeInOneForm(t *testing.T) {
	server := time.Local
	time.Local = time.UTC
	defer func() { time.Local = server }()
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old,
		`INSERT INTO account (id, username, password_hash, totp_enabled_at, created_at, updated_at) VALUES (1, 'owner', 'x', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08.5Z')`,
		`INSERT INTO account_links (id, purpose, token_hash, expires_at, used_at, created_at) VALUES ('l1', 'setup', x'01', '2026-01-08T00:00:08Z', '2026-01-01T00:00:08.5Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO sessions (id, token_hash, created_at, expires_at, last_seen_at, revoked_at) VALUES ('s1', x'01', '2026-01-01T00:00:08Z', '2099-01-01T00:00:08Z', '2026-01-01T00:00:08.123Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO login_challenges (token_hash, expires_at) VALUES (x'01', '2026-01-01T00:05:00Z')`,
		`INSERT INTO oauth_clients (id, name, redirect_uris_json, created_at) VALUES ('c1', 'App', '[]', '2026-01-01T00:00:08Z')`,
		`INSERT INTO oauth_grants (id, client_id, client_name, scope, redirect_uri, code_challenge, code_expires, created_at, last_used_at, revoked_at) VALUES
			('g1', 'c1', 'App', 'read', '', '', '2026-01-01T00:05:08Z', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08.5Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO api_tokens (id, name, token_hash, scope, created_at, last_used_at, expires_at, revoked_at) VALUES
			('t1', 'App', x'01', 'read', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08Z', '2026-01-01T01:00:08Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO entities (id, type, title, properties, metadata, metadata_fetched_at, created_at, updated_at, deleted_at) VALUES
			('event', 'event', 'Lunch', '{"end":"2026-03-08T18:00:00Z","start":"2026-03-08T17:00:00Z"}', '{}', NULL, '2026-01-01T00:00:08.5Z', '2026-01-01T00:00:08Z', NULL),
			('note', 'note', 'Plan', '{}', '{}', NULL, '2026-01-01T00:00:08Z', '2026-01-01T00:00:08Z', '2026-01-02T00:00:08Z'),
			('photo', 'file', 'IMG_1.jpg', '{}', '{"dhash":"00","indexed":true,"kind":"image","taken_at":"2026-03-07T22:30:00Z","thumb":"t"}', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08.123456789Z', '2026-01-01T00:00:08.12Z', NULL),
			('track', 'track', 'Song', '{}', '{}', NULL, '2026-01-01T00:00:09Z', '2026-01-01T00:00:09Z', NULL)`,
		`INSERT INTO relations (id, source_id, target_id, type, created_at) VALUES ('r1', 'event', 'photo', 'attached_to', '2026-01-01T00:00:08Z')`,
		`INSERT INTO activity (id, actor_kind, actor_id, action, undone_at, created_at) VALUES ('a1', 'user', 'owner', 'created', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO uploads (id, name, mime, size, chunk_size, key, store_upload, created_at, expires_at) VALUES ('u1', 'a', '', 1, 1, 'k', '', '2026-01-01T00:00:08Z', '2026-01-02T00:00:08Z')`,
		`INSERT INTO notifications (id, kind, title, created_at, read_at) VALUES ('n1', 'reminder', 'Call', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO push_devices (token, session_id, created_at, last_seen_at) VALUES ('p1', 's1', '2026-01-01T00:00:08Z', '2026-01-01T00:00:08Z')`,
		`INSERT INTO settings (key, value_json, updated_at) VALUES ('time_zone', '"America/New_York"', '2026-01-01T00:00:00Z')`,
		`INSERT INTO music_listens (id, track_id, played_at) VALUES ('m1', 'track', '2026-01-01T00:00:08Z')`,
		`INSERT INTO file_links (token_hash, kind, actor_kind, actor_id, actor_label, created_at, expires_at, used_at) VALUES (x'01', 'upload', 'client', 't1', 'App', '2026-01-01T00:00:08Z', '2026-01-01T00:10:08Z', '2026-01-01T00:00:08Z')`,
	)
	d := upgrade(t, old, path)

	for _, column := range rowsOf(t, d, `SELECT m.name || '.' || c.name FROM (SELECT name FROM sqlite_master WHERE type = 'table') m, pragma_table_info(m.name) c
		WHERE c.type = 'TEXT' AND (c.name LIKE '%\_at' ESCAPE '\' OR c.name LIKE '%\_expires' ESCAPE '\')`) {
		table, name, _ := strings.Cut(column, ".")
		times := rowsOf(t, d, `SELECT `+name+` FROM `+table+` WHERE `+name+` IS NOT NULL`)
		if len(times) == 0 && table != "stray_blobs" {
			t.Errorf("no row of the old database has a %s", column)
		}
		for _, at := range times {
			if len(at) != len("2026-01-01T00:00:08.500000000Z") {
				t.Errorf("%s still holds %s", column, at)
			}
		}
	}
	for _, c := range []struct{ query, want string }{
		{`SELECT group_concat(id, ' ') FROM (SELECT id FROM entities ORDER BY created_at)`, "note photo event track"},
		{`SELECT created_at || ' ' || updated_at FROM entities WHERE id = 'event'`, "2026-01-01T00:00:08.500000000Z 2026-01-01T00:00:08.000000000Z"},
		{`SELECT json_extract(metadata, '$.taken_at') FROM entities WHERE id = 'photo'`, "2026-03-08T03:30:00.000000000Z"},
		{`SELECT properties FROM entities WHERE id = 'event'`, `{"end":"2026-03-08T18:00:00Z","start":"2026-03-08T17:00:00Z"}`},
	} {
		if got := rowsOf(t, d, c.query); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: %q, want %q", c.query, got, c.want)
		}
	}
}

func TestUpgradeMakesSearchMatchTheLibrary(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old,
		`INSERT INTO entities (id, type, title, body, properties, metadata, created_at, updated_at, deleted_at) VALUES
			('01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'book', 'Mort', '', '{"status":"want"}', '{"authors":["Terry Pratchett"],"year":1987}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', NULL),
			('01a23d00-e877-72df-856d-3d3fc4189cb9', 'series', 'Discworld', '', '{"kind":"book"}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', NULL),
			('01a23d01-0f8f-7a9e-9dd4-0f2c27e5e2f7', 'file', 'lease.pdf', NULL, '{}', '{"indexed":true}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', NULL),
			('01a23d01-2a4b-7f2b-b5f4-6a1f6a0a1c55', 'note', 'Pratchett quotes', '', '{}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z')`,
		`INSERT INTO relations (id, source_id, target_id, type, position, label, created_at) VALUES
			('r1', '01a23d00-e877-72df-856d-3d3fc4189cb9', '01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'in_series', 4, '4', '2026-01-01T00:00:00Z')`,
		`INSERT INTO file_texts (entity_id, text, indexed_at) VALUES ('01a23d01-0f8f-7a9e-9dd4-0f2c27e5e2f7', 'the landlord shall repair', '2026-01-01T00:00:00Z')`,
		`INSERT INTO entities_fts (entity_id, title, body, doc_text) VALUES ('01a23d00-a12d-768a-8bac-9fbc6b5513b7', 'Its old title', '', ''), ('long gone', 'landlord', '', '')`,
	)
	d := upgrade(t, old, path)
	q := store.New(d).For(domain.Server)
	for query, want := range map[string]string{"pratchett": "Mort", "discworld": "Discworld Mort", "prachett": "Mort", "landlord": "lease.pdf", "old title": ""} {
		hits, err := q.SearchEntities(context.Background(), query, nil, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, h := range hits {
			titles = append(titles, h.Title)
		}
		if got := strings.Join(titles, " "); got != want {
			t.Errorf("%q finds %q after the upgrade, want %q", query, got, want)
		}
	}
}

func TestUpgradeTellsWhenTitlesWereFinished(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old,
		`INSERT INTO settings (key, value_json, updated_at) VALUES ('time_zone', '"America/New_York"', '2026-01-01T00:00:00Z')`,
		`INSERT INTO entities (id, type, title, body, properties, metadata, created_at, updated_at) VALUES
			('read', 'book', 'Mort', '', '{"status":"done"}', '{}', '2026-01-01T00:00:00Z', '2026-05-01T00:00:00Z'),
			('added-as-read', 'book', 'Emma', '', '{"status":"done"}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			('reading', 'book', 'Dune', '', '{"status":"in_progress"}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, action, changes_json, created_at) VALUES
			('a1', 'read', 'user', 'owner', 'updated', '{"type":"book","before":{"title":"Mort","properties":{"status":"want"}}}', '2026-02-01T12:00:00Z'),
			('a2', 'read', 'user', 'owner', 'updated', '{"type":"book","before":{"title":"Mort","properties":{"status":"in_progress"}}}', '2026-03-02T02:00:00Z'),
			('a3', 'read', 'user', 'owner', 'updated', '{"type":"book","before":{"title":"Mor","properties":{"status":"done"}}}', '2026-05-01T12:00:00Z'),
			('a4', 'reading', 'user', 'owner', 'updated', '{"type":"book","before":{"title":"Dune","properties":{"status":"want"}}}', '2026-03-02T02:00:00Z')`,
	)
	d := upgrade(t, old, path)
	for id, want := range map[string]string{"read": "2026-03-01", "added-as-read": "", "reading": ""} {
		var got string
		if err := d.QueryRow(`SELECT COALESCE(json_extract(properties, '$.finished_on'), '') FROM entities WHERE id = ?`, id).Scan(&got); err != nil || got != want {
			t.Errorf("%s was finished on %q (%v), want %q", id, got, err, want)
		}
	}
}

func TestUpgradeTakesTheSiteOutOfArticleTitles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old, `INSERT INTO entities (id, type, title, body, properties, metadata, created_at, updated_at) VALUES
		('repeats', 'article', 'Garamond - Wikipedia', '', '{}', '{"site":"en.wikipedia.org","words":900}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		('other', 'article', 'Type - a history', '', '{}', '{"site":"example.org"}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
		('siteless', 'article', 'Bees - Honey', '', '{}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)
	d := upgrade(t, old, path)
	for id, want := range map[string]string{"repeats": "Garamond of Wikipedia, 900", "other": "Type - a history of example.org, 0", "siteless": "Bees - Honey of , 0"} {
		var got string
		if err := d.QueryRow(`SELECT title || ' of ' || COALESCE(json_extract(metadata, '$.site'), '') || ', ' || COALESCE(json_extract(metadata, '$.words'), 0) FROM entities WHERE id = ?`, id).Scan(&got); err != nil || got != want {
			t.Errorf("%s is %q (%v), want %q", id, got, err, want)
		}
	}
	var found int
	if err := d.QueryRow(`SELECT COUNT(*) FROM entities_fts WHERE entities_fts MATCH 'title:wikipedia'`).Scan(&found); err != nil || found != 0 {
		t.Errorf("a search still finds %d titles by the site's name (%v)", found, err)
	}
}

func TestUpgradeDropsRemovedFeaturesAndKeepsTheRest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	run(t, old,
		`INSERT INTO entities (id, type, title, body, properties, metadata, locked, version, created_at, updated_at, deleted_at) VALUES
			('account', 'money_account', 'June account', '', '{"currency":"EUR","kind":"current","opening_balance":100}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('transaction', 'transaction', 'June groceries', '', '{"account":"account","amount":12.5,"currency":"EUR","receipt":"receipt"}', '{}', 0, 2, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('trashed-transaction', 'transaction', 'June coffee', '', '{"amount":3}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', '2026-06-02T00:00:00Z'),
			('budget', 'budget', 'June food', NULL, '{"amount":300,"category":"Food"}', '{}', 1, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('workout', 'workout', 'June run', '', '{"date":"2026-06-01","sets":[{"exercise":"Run","seconds":1800}]}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('trashed-routine', 'routine', 'June push day', '', '{"exercises":[{"exercise":"Bench press"}]}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', '2026-06-02T00:00:00Z'),
			('measurement', 'measurement', 'June weight', '', '{"date":"2026-06-01","weight":70}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('health-day', 'health_day', 'June steps', '', '{"date":"2026-06-01","steps":9000}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('note', 'note', 'June plan', 'Paid: [June groceries](arza:transaction)', '{"pinned":true}', '{}', 0, 3, '2026-06-01T00:00:00Z', '2026-06-03T00:00:00Z', NULL),
			('receipt', 'file', 'June receipt.txt', NULL, '{}', '{"key":"files/receipt/original.txt"}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('task', 'task', 'June call', '', '{"due_date":"2026-06-05","due_time":"09:00"}', '{}', 1, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('book', 'book', 'June reading', '', '{"status":"want"}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('series', 'series', 'June books', NULL, '{"kind":"book"}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('bill', 'event', 'June rent', 'Standing order', '{"all_day":true,"cost":900,"currency":"EUR","end_date":"2026-06-01","location":"Bank","repeat":"monthly","repeat_every":1,"start_date":"2026-06-01","subscription":true}', '{}', 0, 4, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', NULL),
			('trashed-event', 'event', 'June concert', '', '{"cost":40.5,"end":"2026-06-10T21:00:00Z","start":"2026-06-10T19:00:00Z"}', '{}', 0, 1, '2026-06-01T00:00:00Z', '2026-06-01T00:00:00Z', '2026-06-02T00:00:00Z')`,
		`INSERT INTO file_texts (entity_id, text, indexed_at) VALUES ('receipt', 'oat milk', '2026-06-01T00:00:00Z')`,
		`INSERT INTO relations (id, source_id, target_id, type, position, created_at) VALUES
			('receipt-transaction', 'receipt', 'transaction', 'attached_to', NULL, '2026-06-01T00:00:00Z'),
			('note-workout', 'note', 'workout', 'attached_to', NULL, '2026-06-01T00:00:00Z'),
			('receipt-note', 'receipt', 'note', 'attached_to', NULL, '2026-06-01T00:00:00Z'),
			('series-book', 'series', 'book', 'in_series', 1, '2026-06-01T00:00:00Z')`,
		`INSERT INTO notifications (id, kind, title, entity_id, created_at) VALUES
			('about-workout', 'reminder', 'June run', 'workout', '2026-06-01T00:00:00Z'),
			('about-task', 'reminder', 'June call', 'task', '2026-06-01T00:00:00Z')`,
		`INSERT INTO devices (id, name, platform, version, token_hash, last_seen, created_at) VALUES ('d1', 'laptop', 'linux', '0.5.0', x'01', '2026-01-02T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO settings (key, value_json, updated_at) VALUES
			('allow_computers', 'true', '2026-06-01T00:00:00Z'),
			('allow_ai_updates', 'true', '2026-06-01T00:00:00Z'),
			('currency', '"EUR"', '2026-06-01T00:00:00Z'),
			('weight_unit', '"kg"', '2026-06-01T00:00:00Z'),
			('theme', '"dark"', '2026-06-01T00:00:00Z')`,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, action, changes_json, created_at) VALUES
			('computer', NULL, 'client', 'c1', 'ran', '{"type":"computer","title":"ls","computer":"laptop","method":"shell","outcome":"exit code 0"}', '2026-06-01T00:00:00Z'),
			('allow-computers', NULL, 'user', 'owner', 'updated', '{"type":"settings","title":"Can use my computers","setting":"allow_computers","before":null,"after":true}', '2026-06-01T00:00:00Z'),
			('account-created', 'account', 'user', 'owner', 'created', '{"type":"money_account","title":"June account"}', '2026-06-01T00:00:00Z'),
			('transaction-updated', 'transaction', 'client', 'c1', 'updated', '{"type":"transaction","title":"June groceries","before":{"title":"Groceries","properties":{"amount":10}}}', '2026-06-01T00:00:00Z'),
			('transaction-deleted', 'trashed-transaction', 'user', 'owner', 'deleted', '{"type":"transaction","title":"June coffee"}', '2026-06-01T00:00:00Z'),
			('receipt-linked-to-transaction', 'receipt', 'user', 'owner', 'linked', '{"type":"file","title":"June receipt.txt","target":"transaction","target_title":"June groceries","relation":"attached_to"}', '2026-06-01T00:00:00Z'),
			('note-unlinked-from-routine', 'note', 'user', 'owner', 'unlinked', '{"type":"note","title":"June plan","target":"trashed-routine","relation":"attached_to"}', '2026-06-01T00:00:00Z'),
			('purged-workout-deleted', NULL, 'user', 'owner', 'deleted', '{"type":"workout","title":"June swim"}', '2026-06-01T00:00:00Z'),
			('currency-set', NULL, 'user', 'owner', 'updated', '{"type":"settings","title":"Currency","setting":"currency","before":null,"after":"EUR"}', '2026-06-01T00:00:00Z'),
			('weight-unit-set', NULL, 'user', 'owner', 'updated', '{"type":"settings","title":"Weight unit","setting":"weight_unit","before":null,"after":"kg"}', '2026-06-01T00:00:00Z'),
			('theme-set', NULL, 'user', 'owner', 'updated', '{"type":"settings","title":"Theme","setting":"theme","before":null,"after":"dark"}', '2026-06-01T00:00:00Z'),
			('note-created', 'note', 'user', 'owner', 'created', '{"type":"note","title":"June plan"}', '2026-06-01T00:00:00Z'),
			('receipt-linked-to-note', 'receipt', 'user', 'owner', 'linked', '{"type":"file","title":"June receipt.txt","target":"note","target_title":"June plan","relation":"attached_to"}', '2026-06-01T00:00:00Z'),
			('bill-updated', 'bill', 'user', 'owner', 'updated', '{"type":"event","title":"June rent","before":{"title":"Rent","properties":{"cost":850}}}', '2026-06-01T00:00:00Z')`,
	)
	untouched := []string{
		`SELECT id, type, title, body, metadata, parent_id, version, locked, created_at, updated_at, deleted_at FROM entities
			WHERE id IN ('note', 'receipt', 'task', 'book', 'series', 'bill', 'trashed-event') ORDER BY id`,
		`SELECT id, properties FROM entities WHERE id IN ('note', 'receipt', 'task', 'book', 'series') ORDER BY id`,
		`SELECT entity_id, text FROM file_texts`,
		`SELECT * FROM relations WHERE id IN ('receipt-note', 'series-book') ORDER BY id`,
		`SELECT id, kind, title, body, entity_id, created_at, read_at FROM notifications WHERE id = 'about-task'`,
		`SELECT * FROM activity WHERE id IN ('theme-set', 'note-created', 'receipt-linked-to-note', 'bill-updated') ORDER BY id`,
	}
	before := make([][]string, len(untouched))
	for i, q := range untouched {
		before[i] = rowsOf(t, old, q)
	}
	d := upgrade(t, old, path)
	for i, q := range untouched {
		after := rowsOf(t, d, q)
		for j := range after {
			after[j] = strings.ReplaceAll(after[j], ".000000000Z", "Z")
		}
		if !slices.Equal(after, before[i]) {
			t.Errorf("%s\nbefore the upgrade: %s\nafter it: %s", q, strings.Join(before[i], "\n"), strings.Join(after, "\n"))
		}
	}
	for _, c := range []struct {
		what, query string
		want        []string
	}{
		{"items", `SELECT id FROM entities ORDER BY id`, []string{"bill", "book", "note", "receipt", "series", "task", "trashed-event"}},
		{"search", `SELECT entity_id FROM entities_fts WHERE entities_fts MATCH 'june' ORDER BY entity_id`, []string{"bill", "book", "note", "receipt", "series", "task"}},
		{"typo search", `SELECT entity_id FROM entities_trgm WHERE entities_trgm MATCH 'june' ORDER BY entity_id`, []string{"bill", "book", "note", "receipt", "series", "task"}},
		{"links", `SELECT id FROM relations ORDER BY id`, []string{"receipt-note", "series-book"}},
		{"notifications", `SELECT id FROM notifications`, []string{"about-task"}},
		{"settings", `SELECT key || '=' || value_json FROM settings ORDER BY key`, []string{"allow_ai_updates=true", `theme="dark"`}},
		{"tables of paired computers", `SELECT name FROM sqlite_master WHERE name = 'devices'`, nil},
		{"activity", `SELECT id FROM activity ORDER BY id`, []string{"bill-updated", "note-created", "receipt-linked-to-note", "theme-set"}},
		{"events", `SELECT properties FROM entities WHERE type = 'event' ORDER BY id`, []string{
			`{"all_day":true,"end_date":"2026-06-01","location":"Bank","repeat":"monthly","repeat_every":1,"start_date":"2026-06-01"}`,
			`{"end":"2026-06-10T21:00:00Z","start":"2026-06-10T19:00:00Z"}`,
		}},
	} {
		if got := rowsOf(t, d, c.query); !slices.Equal(got, c.want) {
			t.Errorf("%s after the upgrade: %q, want %q", c.what, got, c.want)
		}
	}
}

func rowsOf(t *testing.T, d *sql.DB, query string) []string {
	t.Helper()
	rows, err := d.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		cells := make([]sql.NullString, len(cols))
		dest := make([]any, len(cols))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		line := make([]string, len(cols))
		for i, c := range cells {
			if line[i] = c.String; !c.Valid {
				line[i] = "NULL"
			}
		}
		out = append(out, strings.Join(line, " | "))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
