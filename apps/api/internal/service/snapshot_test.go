package service

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func TestSignedInRequestsAreNotChangesWorthASnapshot(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer mainDB.Close()
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{DataDir: dir}, store.New(mainDB), mgr, live.NewHub(), nil)
	if err := s.EnsureDevAccount(ctx, "owner", "arza-dev-password"); err != nil {
		t.Fatal(err)
	}
	res, err := s.SignIn(ctx, "owner", "arza-dev-password", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mainDB.Exec(`UPDATE sessions SET last_seen_at = '2026-01-01T00:00:00Z'`); err != nil {
		t.Fatal(err)
	}

	before, err := s.library.Changes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := s.AuthenticateSession(ctx, res.SessionToken); err != nil {
			t.Fatal(err)
		}
	}
	var seen string
	if err := mainDB.QueryRow(`SELECT last_seen_at FROM sessions`).Scan(&seen); err != nil || seen == "2026-01-01T00:00:00Z" {
		t.Fatalf("the session's last use wasn't recorded: %q %v", seen, err)
	}
	after, _ := s.library.Changes(ctx)
	if after != before {
		t.Fatalf("signed-in requests count as %d changes to snapshot", after-before)
	}
	if err := s.UpdateSetting(access.AsServer(ctx), "theme", "dark"); err != nil {
		t.Fatal(err)
	}
	if changed, _ := s.library.Changes(ctx); changed == after {
		t.Fatal("a real change isn't counted")
	}
}
