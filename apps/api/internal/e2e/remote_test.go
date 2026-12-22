package e2e

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/s3test"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type disklessServer struct {
	*service.Service
	t    *testing.T
	mgr  *storage.Manager
	dir  string
	stop func()
}

func startDisklessServer(t *testing.T, link *s3test.Link) *disklessServer {
	t.Helper()
	return startDisklessServerWith(t, link.Config())
}

func startDisklessServerWith(t *testing.T, s3 storage.S3Config) *disklessServer {
	t.Helper()
	dir := t.TempDir()
	mgr, err := storage.New(dir, s3)
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Acquire(t.Context(), 5*time.Minute, nil); err != nil {
		t.Fatalf("take the bucket: %v", err)
	}
	saved, err := mgr.UseNewest(t.Context())
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	svc := newService(t, config.Config{DataDir: dir, AllowPrivateNetwork: true}, store.New(mainDB), mgr)
	if saved {
		if err := svc.MatchesBucket(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	running, end := context.WithCancel(context.Background())
	svc.StartBackground(running)
	s := &disklessServer{Service: svc, t: t, mgr: mgr, dir: dir}
	s.stop = func() {
		t.Helper()
		end()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := svc.Shutdown(ctx); err != nil {
			t.Fatalf("shutdown: %v", err)
		}
		mainDB.Close()
	}
	return s
}

func (s *disklessServer) write(title string) {
	s.t.Helper()
	if _, err := s.CreateEntity(userCtx("owner"), service.CreateEntityInput{Type: "note", Title: title}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *disklessServer) has(want ...string) {
	s.t.Helper()
	rows, err := storeOf(s.Service).DB().Query(`SELECT title FROM entities WHERE type = 'note' ORDER BY title`)
	if err != nil {
		s.t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			s.t.Fatal(err)
		}
		got = append(got, title)
	}
	if !slices.Equal(got, want) {
		s.t.Fatalf("the server has %v, want %v", got, want)
	}
}

func TestDisklessRestartKeepsTheLastWrite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s3 := s3test.New(t).Link().Config()
		s3.SnapshotPassphrase = "test passphrase"
		first := startDisklessServerWith(t, s3)
		first.write("just before the redeploy")
		first.stop()
		second := startDisklessServerWith(t, s3)
		second.has("just before the redeploy")
		second.stop()
	})
}

func TestABucketAwayForTwoMinutesLosesNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		s := startDisklessServer(t, bucket.Link())
		s.write("before")
		synctest.Sleep(3 * time.Minute)
		bucket.Down(true)
		synctest.Sleep(time.Minute)
		s.write("during")
		synctest.Sleep(time.Minute)
		bucket.Down(false)
		synctest.Sleep(3 * time.Minute)

		select {
		case <-s.mgr.Lost():
			t.Fatal("the server gave up a bucket nobody else took")
		default:
		}
		fetched := filepath.Join(t.TempDir(), "arza.db")
		reader, err := storage.New(t.TempDir(), bucket.Link().Config())
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := reader.CopyOfNewest(t.Context(), fetched); !ok || err != nil {
			t.Fatalf("read the newest snapshot: %v %v", ok, err)
		}
		d, err := db.Open(fetched)
		if err != nil {
			t.Fatal(err)
		}
		var n int
		if err := d.QueryRow(`SELECT count(*) FROM entities WHERE title IN ('before', 'during')`).Scan(&n); err != nil || n != 2 {
			t.Fatalf("the newest snapshot has %d of the 2 notes (%v)", n, err)
		}
		d.Close()
		s.stop()
	})
}

func TestChangesMadeWhileAnotherServerTookOverAreKept(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		link := bucket.Link()
		cut := startDisklessServer(t, link)
		cut.write("saved")
		synctest.Sleep(3 * time.Minute)
		link.Down(true)
		cut.write("cut off")

		next := startDisklessServer(t, bucket.Link())
		next.has("saved")
		next.write("next server")
		link.Down(false)
		<-cut.mgr.Lost()
		cut.stop()
		next.stop()

		kept := bucket.Keys(t, "set-aside/")
		if len(kept) != 1 {
			t.Fatalf("the bucket keeps %v of the server that lost it", kept)
		}
		after := startDisklessServer(t, bucket.Link())
		after.has("next server", "saved")
		after.stop()

		look := startDisklessServer(t, bucket.Link())
		look.stop()
		if _, err := look.mgr.Restore(t.Context(), kept[0]); err != nil {
			t.Fatalf("restore what was kept: %v", err)
		}
		d, err := db.Open(filepath.Join(look.dir, "arza.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer d.Close()
		var n int
		if err := d.QueryRow(`SELECT count(*) FROM entities WHERE title = 'cut off'`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("what was kept has %d of the note written while cut off (%v)", n, err)
		}
	})
}

func TestAChangeByAnotherProcessIsSavedToTheBucket(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := s3test.New(t)
		s := startDisklessServer(t, bucket.Link())
		s.write("here")
		synctest.Sleep(3 * time.Minute)
		saved := len(bucket.Keys(t, "snapshots/2"))
		synctest.Sleep(10 * time.Minute)
		if n := len(bucket.Keys(t, "snapshots/2")); n != saved {
			t.Fatalf("saved %d more snapshots while nothing changed", n-saved)
		}

		other, err := db.Open(filepath.Join(s.dir, "arza.db"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := other.Exec(`INSERT INTO settings (key, value_json, updated_at) VALUES ('theme', '"dark"', '2026-01-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		other.Close()
		synctest.Sleep(time.Minute)
		if n := len(bucket.Keys(t, "snapshots/2")); n != saved+1 {
			t.Fatalf("saved %d snapshots a minute after another process changed the database, want 1", n-saved)
		}
		s.stop()
	})
}
