package service

import (
	"context"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func withAccount(t *testing.T) (s *Service, session string) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mainDB.Close() })
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	s = New(config.Config{DataDir: dir}, store.New(mainDB), mgr, live.NewHub(), nil)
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
	return s, res.SessionToken
}

func TestSignedInRequestsAreNotChangesWorthASnapshot(t *testing.T) {
	ctx := context.Background()
	s, session := withAccount(t)
	before, err := s.library.Mark(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, err := s.AuthenticateSession(ctx, session); err != nil {
			t.Fatal(err)
		}
	}
	var seen string
	if err := s.library.ForSnapshot().QueryRow(`SELECT last_seen_at FROM sessions`).Scan(&seen); err != nil || seen == "2026-01-01T00:00:00Z" {
		t.Fatalf("the session's last use wasn't recorded: %q %v", seen, err)
	}
	after, _ := s.library.Mark(ctx)
	if after != before {
		t.Fatalf("signed-in requests count as changes to snapshot: %v, then %v", before, after)
	}
	if err := s.UpdateSettings(access.AsServer(ctx), SettingsChange{Theme: new(ThemeDark)}); err != nil {
		t.Fatal(err)
	}
	if changed, _ := s.library.Mark(ctx); changed == after {
		t.Fatal("a real change isn't counted")
	}
}

func TestAChangeIsUnsavedWhateverHappensToTheConnection(t *testing.T) {
	ctx := context.Background()
	s, _ := withAccount(t)
	reconnect := func() {
		t.Helper()
		limited, cancel := context.WithTimeout(ctx, 10*time.Millisecond)
		defer cancel()
		var n int
		err := s.library.ForSnapshot().QueryRowContext(limited, `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c) SELECT count(*) FROM c`).Scan(&n)
		if err == nil {
			t.Fatal("an endless query ended")
		}
	}
	reconnect()
	if err := s.MatchesBucket(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(access.AsServer(ctx), SettingsChange{Theme: new(ThemeDark)}); err != nil {
		t.Fatal(err)
	}
	reconnect()
	if _, unsaved, err := s.unsaved(ctx); err != nil || !unsaved {
		t.Fatalf("a change counts as saved after another request was cut off (%v)", err)
	}
}

func TestAChangeAfterARequestInFlightIsUnsaved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		s, session := withAccount(t)
		who, err := s.AuthenticateSession(ctx, session)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.library.ForSnapshot().Exec(`UPDATE sessions SET last_seen_at = '1990-01-01T00:00:00Z'`); err != nil {
			t.Fatal(err)
		}
		matched := make(chan error, 1)
		if err := s.library.Server(ctx, func(tx *store.Admin) error {
			go func() { matched <- s.MatchesBucket(ctx) }()
			synctest.Wait()
			return tx.TouchSession(ctx, who.SessionID)
		}); err != nil {
			t.Fatal(err)
		}
		if err := <-matched; err != nil {
			t.Fatal(err)
		}
		if _, err := s.library.ForSnapshot().Exec(`UPDATE account SET username = 'renamed'`); err != nil {
			t.Fatal(err)
		}
		if _, unsaved, err := s.unsaved(ctx); err != nil || !unsaved {
			t.Fatalf("a change of one row counts as saved (%v)", err)
		}
	})
}
