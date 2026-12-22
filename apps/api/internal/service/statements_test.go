package service

import (
	"context"
	"io"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/largetest"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
	"github.com/hrayki/arza/apps/api/internal/testtools"
)

func TestReadsRunNoMoreStatementsInALargerLibrary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "arza.db")
	made, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := made.Close(); err != nil {
		t.Fatal(err)
	}
	listened, heard := testtools.Listen(t, path)
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{DataDir: dir}, store.New(listened), mgr, live.NewHub(), nil)
	if err := s.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	size := largetest.Size{Photos: 20, Files: 10, Notes: 20, Scheduled: 20, Titles: 48, Episodes: 40, Tracks: 20, Listens: 30, Activity: 30}
	grow := func(size largetest.Size) {
		t.Helper()
		if err := s.library.Server(context.Background(), func(tx *store.Admin) error { return largetest.Fill(context.Background(), tx, size) }); err != nil {
			t.Fatal(err)
		}
	}
	grow(size)
	one := func(typ string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		if err := listened.QueryRow(`SELECT e.id FROM entities e LEFT JOIN relations r ON r.source_id = e.id OR r.target_id = e.id
			WHERE e.type = ? AND e.deleted_at IS NULL ORDER BY r.id IS NULL, e.id LIMIT 1`, typ).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	note, book, series, show := one("note"), one("book"), one("series"), one("show")
	reads := map[string]func(ctx context.Context) error{
		"photos":       func(ctx context.Context) error { _, err := s.ListPhotos(ctx, PhotosQuery{}); return err },
		"photo months": func(ctx context.Context) error { _, err := s.PhotoMonths(ctx, PhotosQuery{}, ""); return err },
		"a month's photos": func(ctx context.Context) error {
			_, err := s.PhotosOfMonth(ctx, "2025-06", PhotosQuery{}, "")
			return err
		},
		"favourite photos": func(ctx context.Context) error {
			_, err := s.ListPhotos(ctx, PhotosQuery{Favourite: true, Year: 2025})
			return err
		},
		"on this day":  func(ctx context.Context) error { _, err := s.PhotosOnThisDay(ctx, ""); return err },
		"alike photos": func(ctx context.Context) error { _, err := s.ListPhotoDuplicates(ctx); return err },
		"items": func(ctx context.Context) error {
			_, err := s.ListEntities(ctx, domain.ListFilter{Limit: 500})
			return err
		},
		"rows": func(ctx context.Context) error {
			items, err := s.ListEntities(ctx, domain.ListFilter{Limit: 500})
			if err == nil {
				_, err = s.Rows(ctx, items)
			}
			return err
		},
		"search":      func(ctx context.Context) error { _, err := s.Search(ctx, "harbor", nil, "", 200); return err },
		"file search": func(ctx context.Context) error { _, err := s.Search(ctx, "harbor", nil, "text", 200); return err },
		"files":       func(ctx context.Context) error { _, err := s.ListFiles(ctx, FilesQuery{Limit: 500}); return err },
		"tasks":       func(ctx context.Context) error { _, err := s.ListTasks(ctx, TasksQuery{Limit: 500}); return err },
		"done tasks": func(ctx context.Context) error {
			_, err := s.ListTasks(ctx, TasksQuery{Done: true, Limit: 500})
			return err
		},
		"music": func(ctx context.Context) error { _, err := s.GetMusic(ctx); return err },
		"songs": func(ctx context.Context) error { _, err := s.ListSongs(ctx, SongsQuery{Limit: 500}); return err },
		"playlist songs": func(ctx context.Context) error {
			_, err := s.ListSongs(ctx, SongsQuery{PlaylistID: new(domain.NewID())})
			return err
		},
		"trash":        func(ctx context.Context) error { _, err := s.ListTrash(ctx, nil, 200, 0); return err },
		"pinned notes": func(ctx context.Context) error { _, err := s.PinnedNotes(ctx); return err },
		"notes":        func(ctx context.Context) error { _, err := s.ListNotes(ctx, nil, 200, 0); return err },
		"highlights":   func(ctx context.Context) error { _, err := s.ListHighlights(ctx); return err },
		"links":        func(ctx context.Context) error { _, err := s.EntityLinks(ctx, note); return err },
		"connections":  func(ctx context.Context) error { _, err := s.Connections(ctx, note); return err },
		"schedule": func(ctx context.Context) error {
			_, err := s.ListSchedule(ctx, "2025-01-01", "2026-12-31", "")
			return err
		},
		"a day":         func(ctx context.Context) error { _, err := s.GetDay(ctx, "2026-01-01", ""); return err },
		"home":          func(ctx context.Context) error { _, err := s.Home(ctx, ""); return err },
		"folders":       func(ctx context.Context) error { _, err := s.FoldersIn(ctx, nil); return err },
		"count shows":   func(ctx context.Context) error { _, err := s.CountShows(ctx); return err },
		"up next":       func(ctx context.Context) error { _, err := s.UpNext(ctx); return err },
		"all series":    func(ctx context.Context) error { _, err := s.ListSeries(ctx, ""); return err },
		"one series":    func(ctx context.Context) error { _, err := s.GetSeries(ctx, series); return err },
		"show progress": func(ctx context.Context) error { _, err := s.ShowProgress(ctx, show); return err },
		"a book":        func(ctx context.Context) error { _, err := s.GetEntity(ctx, book); return err },
		"music stats":   func(ctx context.Context) error { _, err := s.MusicStats(ctx, 0); return err },
		"activity": func(ctx context.Context) error {
			_, err := s.ListActivity(ctx, domain.ActivityFilter{}, 200, 0)
			return err
		},
		"notifications": func(ctx context.Context) error { _, err := s.ListNotifications(ctx); return err },
		"settings":      func(ctx context.Context) error { _, err := s.GetSettings(ctx); return err },
		"export": func(ctx context.Context) error {
			if who, _ := domain.PrincipalFrom(ctx); !who.IsOwner() {
				return nil
			}
			return s.ExportZip(ctx, io.Discard)
		},
	}
	ai := domain.WithPrincipal(context.Background(), domain.Principal{Actor: domain.Actor{Kind: domain.ActorClient, ID: "client", Label: "Client"}})
	count := func() map[string]int {
		t.Helper()
		out := map[string]int{}
		for name, read := range reads {
			for who, ctx := range map[string]context.Context{"the owner": owner, "an AI client": ai} {
				heard.Take()
				if err := read(ctx); err != nil && domain.ReasonOf(err) != domain.Missing {
					t.Fatalf("%s for %s: %v", name, who, err)
				}
				out[name+" for "+who] = len(heard.Take())
			}
		}
		return out
	}
	before := count()
	grow(largetest.Size{Photos: 60, Files: 30, Notes: 60, Scheduled: 60, Titles: 144, Episodes: 120, Tracks: 60, Listens: 90, Activity: 90})
	const onlyWhenFound = 3
	for read, n := range count() {
		if n > before[read]+onlyWhenFound {
			t.Errorf("%s: %d statements in a small library, %d in one four times as large. Read the rows together, not one by one", read, before[read], n)
		}
	}
}
