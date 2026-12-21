package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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
	type wakeup struct{ Token, Kind string }
	wakeups := make(chan wakeup, 10)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in wakeup
		_ = json.NewDecoder(r.Body).Decode(&in)
		wakeups <- in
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
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{DataDir: dir, AllowPrivateNetwork: true, PushRelay: relay.URL}
	svc := service.New(cfg, store.New(mainDB), mgr, live.NewHub(), nil)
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

	phone("last")

	var ve *domain.ValidationError
	if err := svc.RegisterPushDevice(unregistered, "  ", ""); !errors.As(err, &ve) {
		t.Fatalf("an empty token was taken: %v", err)
	}
	if err := svc.RegisterPushDevice(aiCtx("script"), "from-api-token", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("an API token registered a phone: %v", err)
	}

	svc.NotifyRead()
	var got []wakeup
	for !slices.ContainsFunc(got, func(w wakeup) bool { return w.Token == "last" }) {
		select {
		case w := <-wakeups:
			got = append(got, w)
		case <-time.After(5 * time.Second):
			t.Fatalf("the last phone wasn't woken, only %v", got)
		}
	}
	if want := []wakeup{{"live", "read"}, {"uninstalled", "read"}, {"last", "read"}}; !slices.Equal(got, want) {
		t.Fatalf("the relay was asked to wake %v, want %v", got, want)
	}
	tokens, err := svc.Store().Q().ListPushTokens(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tokens, []string{"live", "last"}) {
		t.Fatalf("devices left after the wakeup: %v, want live and last", tokens)
	}
}
