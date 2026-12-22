package db_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type song struct {
	id, album, artist, albumArtist string
	number                         int
	compilation, trashed           bool
	editedArtist                   string
}

func TestUpgradeSplitsAlbumsThatOnlyShareATitle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "arza.db")
	old := openRelease050(t, path)
	insert := func(id, typ, title string, properties, metadata map[string]any, at int, locked, trashed bool) {
		t.Helper()
		p, _ := json.Marshal(properties)
		m, _ := json.Marshal(metadata)
		when := fmt.Sprintf("2026-01-01T00:%02d:00Z", at)
		var deleted any
		if trashed {
			deleted = when
		}
		if _, err := old.Exec(`INSERT INTO entities (id, type, title, properties, metadata, locked, created_at, updated_at, deleted_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, typ, title, string(p), string(m), locked, when, when, deleted); err != nil {
			t.Fatal(err)
		}
	}
	artists := map[string]bool{}
	artist := func(name string) {
		if !artists[name] {
			artists[name] = true
			insert(name, "artist", name, nil, nil, 0, false, false)
		}
	}
	album := func(id, title, by string, metadata map[string]any, locked, trashed bool) {
		artist(by)
		insert(id, "album", title, map[string]any{"artist": by}, metadata, 0, locked, trashed)
	}
	album("locked", "Greatest Hits", "Queen", nil, true, false)
	album("flat", "Best Of", "Toto", nil, false, false)
	album("compilation", "Summer", "Toto", nil, false, false)
	album("flagged", "Christmas", "Toto", nil, false, false)
	album("catalog", "Gold", "Queen", map[string]any{"provider": "musicbrainz"}, false, false)
	album("renamed", "Live", "Freddie", nil, false, false)
	album("binned", "Demos", "Queen", nil, false, true)
	album("corrected", "Duets", "Queen", nil, false, false)
	if _, err := old.Exec(`INSERT INTO activity (id, entity_id, actor_kind, actor_id, action, changes_json, created_at) VALUES ('fix', 'corrected', 'user', 'me', 'updated', '{}', '2026-01-02T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}

	songs := []song{
		{id: "q1", album: "locked", artist: "Queen", albumArtist: "queen", number: 1},
		{id: "a1", album: "locked", artist: "ABBA", albumArtist: "ABBA", number: 4},
		{id: "a2", album: "locked", artist: "ABBA", albumArtist: "ABBA", number: 5, trashed: true},
		{id: "edited", album: "locked", artist: "ABBA", albumArtist: "ABBA", number: 6, editedArtist: "Cher"},
		{id: "t1", album: "flat", artist: "Toto", number: 1},
		{id: "n1", album: "flat", artist: "Nena", number: 1},
		{id: "n2", album: "flat", artist: "Nena", number: 9},
		{id: "s1", album: "compilation", artist: "Toto", number: 1},
		{id: "s2", album: "compilation", artist: "Nena", number: 2},
		{id: "s3", album: "compilation", artist: "Cher", number: 3},
		{id: "c1", album: "flagged", artist: "Toto", number: 1, compilation: true},
		{id: "c2", album: "flagged", artist: "Nena", number: 1, compilation: true},
		{id: "g1", album: "catalog", artist: "Queen", number: 1},
		{id: "g2", album: "catalog", artist: "Nena", number: 1},
		{id: "g3", album: "catalog", artist: "ABBA", albumArtist: "ABBA", number: 2},
		{id: "r1", album: "renamed", artist: "Cher", albumArtist: "Cher", number: 1},
		{id: "r2", album: "renamed", artist: "Queen", albumArtist: "Queen", number: 1},
		{id: "r3", album: "renamed", artist: "Queen", albumArtist: "Queen", number: 2},
		{id: "d1", album: "binned", artist: "Queen", albumArtist: "Queen", number: 1},
		{id: "d2", album: "binned", artist: "ABBA", albumArtist: "ABBA", number: 1},
		{id: "e1", album: "corrected", artist: "Queen", albumArtist: "Queen", number: 1},
		{id: "e2", album: "corrected", artist: "Nena", albumArtist: "Nena", number: 2},
	}
	for i, s := range songs {
		artist(s.artist)
		tags := map[string]any{"album": rowsOf(t, old, `SELECT title FROM entities WHERE id = '`+s.album+`'`)[0], "artist": s.artist}
		if s.albumArtist != "" {
			tags["album_artist"] = s.albumArtist
		}
		if s.compilation {
			tags["compilation"] = "1"
		}
		credited := s.artist
		if s.editedArtist != "" {
			artist(s.editedArtist)
			credited = s.editedArtist
		}
		insert("file-"+s.id, "file", s.id+".mp3", nil, map[string]any{"tags": tags, "indexed": true, "kind": "audio"}, i+1, false, s.trashed)
		insert(s.id, "track", s.id, map[string]any{"file": "file-" + s.id, "album": s.album, "artist": credited, "track_number": s.number}, nil, i+1, false, s.trashed)
	}

	d := upgrade(t, old, path)
	got := rowsOf(t, d, `SELECT t.id, CASE WHEN length(a.id) = 36 THEN 'new' ELSE a.id END, a.title, json_extract(a.properties, '$.artist'), a.locked, a.deleted_at IS NOT NULL
		FROM entities t JOIN entities a ON a.id = json_extract(t.properties, '$.album') ORDER BY t.created_at`)
	want := []string{
		"q1 | locked | Greatest Hits | Queen | 1 | 0",
		"a1 | new | Greatest Hits | ABBA | 1 | 0",
		"a2 | new | Greatest Hits | ABBA | 1 | 0",
		"edited | locked | Greatest Hits | Queen | 1 | 0",
		"t1 | flat | Best Of | Toto | 0 | 0",
		"n1 | new | Best Of | Nena | 0 | 0",
		"n2 | new | Best Of | Nena | 0 | 0",
		"s1 | compilation | Summer | Toto | 0 | 0",
		"s2 | compilation | Summer | Toto | 0 | 0",
		"s3 | compilation | Summer | Toto | 0 | 0",
		"c1 | flagged | Christmas | Toto | 0 | 0",
		"c2 | flagged | Christmas | Toto | 0 | 0",
		"g1 | catalog | Gold | Queen | 0 | 0",
		"g2 | catalog | Gold | Queen | 0 | 0",
		"g3 | new | Gold | ABBA | 0 | 0",
		"r1 | new | Live | Cher | 0 | 0",
		"r2 | renamed | Live | Freddie | 0 | 0",
		"r3 | renamed | Live | Freddie | 0 | 0",
		"d1 | binned | Demos | Queen | 0 | 1",
		"d2 | new | Demos | ABBA | 0 | 1",
		"e1 | corrected | Duets | Queen | 0 | 0",
		"e2 | corrected | Duets | Queen | 0 | 0",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("tracks after the upgrade: %q, want %q", got, want)
	}
	for _, c := range []struct{ what, query, want string }{
		{"albums", `SELECT count(*) FROM entities WHERE type = 'album'`, "13"},
		{"when the new album of two tracks was made", `SELECT created_at FROM entities WHERE type = 'album' AND title = 'Best Of' AND id != 'flat'`, "2026-01-01T00:06:00.000000000Z"},
	} {
		if got := rowsOf(t, d, c.query); !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	found, err := store.New(d).For(domain.Server).SearchEntities(context.Background(), "nena", []domain.Type{domain.TypeAlbum}, "", 10)
	if err != nil || len(found) != 1 || found[0].Title != "Best Of" {
		t.Errorf("searching for the artist of a split album finds %v: %v", found, err)
	}

	everything := `SELECT * FROM entities ORDER BY id`
	before := rowsOf(t, d, everything)
	again(t, d)
	if after := rowsOf(t, d, everything); !slices.Equal(after, before) {
		t.Errorf("splitting a second time changed the library:\n%q\n%q", before, after)
	}
}

func again(t *testing.T, d *sql.DB) {
	t.Helper()
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SplitAlbums(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}
