package e2e

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func startDisklessServer(t *testing.T, bucket media.Store) *service.Service {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	mgr, err := storage.NewRemote(dir, bucket, "test passphrase")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.AcquireLease(ctx, 5*time.Second, nil); err != nil {
		t.Fatalf("acquire lease: %v", err)
	}
	dbPath := filepath.Join(dir, "arza.db")
	if _, err := mgr.RestoreLatestRemote(ctx, dbPath); err != nil {
		t.Fatalf("restore: %v", err)
	}
	mainDB, err := db.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mainDB.Close() })
	openDB, err := db.OpenData(filepath.Join(dir, "opendata.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { openDB.Close() })
	return service.New(config.Config{DataDir: dir, AllowPrivateNetwork: true}, store.New(mainDB, openDB), mgr, live.NewHub(), nil)
}

func TestDisklessRestartKeepsTheLastWrite(t *testing.T) {
	bucket := media.Dir(t.TempDir())
	uctx := userCtx("owner")

	first := startDisklessServer(t, bucket)
	if err := first.EnsureDevAccount(context.Background(), "owner", "arza-dev-password"); err != nil {
		t.Fatal(err)
	}
	note, err := first.CreateEntity(uctx, service.CreateEntityInput{Type: "note", Title: "Written just before the redeploy"})
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	second := startDisklessServer(t, bucket)
	got, err := second.GetEntity(uctx, note.ID)
	if err != nil {
		t.Fatalf("note written right before shutdown is gone after restart: %v", err)
	}
	if got.Title != note.Title {
		t.Fatalf("restored title %q, want %q", got.Title, note.Title)
	}
}
