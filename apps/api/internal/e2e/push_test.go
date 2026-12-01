package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func TestWakeupsReachOnlySignedInPhonesAndDropGoneOnes(t *testing.T) {
	var mu sync.Mutex
	got := map[string]string{}
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Token, Kind string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		got[in.Token] = in.Kind
		mu.Unlock()
		if in.Token == "uninstalled" {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer relay.Close()

	dir := t.TempDir()
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer mainDB.Close()
	openDB, err := db.OpenData(filepath.Join(dir, "opendata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer openDB.Close()
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: dir, AllowPrivateNetwork: true, PushRelay: relay.URL}
	svc := service.New(cfg, store.New(mainDB, openDB), mgr, live.NewHub(), nil)
	ctx := context.Background()

	inv, err := svc.CreateSetupInvite(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.AcceptSetupInvite(ctx, inv, "owner", "super-secret-pw", "test"); err != nil {
		t.Fatal(err)
	}
	phone := func(token string) context.Context {
		res, err := svc.SignIn(ctx, "owner", "super-secret-pw", "phone")
		if err != nil {
			t.Fatal(err)
		}
		p, err := svc.AuthenticateSession(ctx, res.SessionToken)
		if err != nil {
			t.Fatal(err)
		}
		pctx := domain.WithPrincipal(ctx, p)
		if err := svc.RegisterPushDevice(pctx, token, "Phone"); err != nil {
			t.Fatalf("register %s: %v", token, err)
		}
		return pctx
	}
	phone("live")
	phone("uninstalled")
	if err := svc.SignOut(phone("signed-out")); err != nil {
		t.Fatal(err)
	}
	unregistered := phone("unregistered")
	if err := svc.UnregisterPushDevice(unregistered, "unregistered"); err != nil {
		t.Fatal(err)
	}

	var ve *domain.ValidationError
	if err := svc.RegisterPushDevice(unregistered, "  ", ""); !errors.As(err, &ve) {
		t.Fatalf("an empty token was taken: %v", err)
	}
	if err := svc.RegisterPushDevice(aiCtx("script"), "from-api-token", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("an API token registered a phone: %v", err)
	}

	svc.NotifyRead()
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || got["live"] != "read" || got["uninstalled"] != "read" {
		t.Fatalf("the relay was asked to wake %v, want live and uninstalled", got)
	}
	tokens, err := svc.Store().Q().ListPushTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tokens, []string{"live"}) {
		t.Fatalf("devices left after the wakeup: %v, want only live", tokens)
	}
}
