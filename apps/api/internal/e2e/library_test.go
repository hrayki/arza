package e2e

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

var stores sync.Map

func newService(t *testing.T, cfg config.Config, st *store.Store, mgr *storage.Manager) *service.Service {
	t.Helper()
	svc := service.New(cfg, st, mgr, live.NewHub(), nil)
	stores.Store(svc, st)
	t.Cleanup(func() { stores.Delete(svc) })
	return svc
}

func storeOf(svc *service.Service) *store.Store {
	st, _ := stores.Load(svc)
	return st.(*store.Store)
}

func everything(svc *service.Service) *store.Queries {
	return storeOf(svc).For(domain.Server)
}

func asServer(t *testing.T, svc *service.Service, fn func(tx *store.Admin) error) {
	t.Helper()
	if err := storeOf(svc).Admin(context.Background(), domain.Server, fn); err != nil {
		t.Fatal(err)
	}
}

func insert(t *testing.T, svc *service.Service, e *domain.Entity) uuid.UUID {
	t.Helper()
	e.ID = domain.NewID()
	if e.Properties == nil {
		e.Properties = map[string]any{}
	}
	if e.Metadata == nil {
		e.Metadata = map[string]any{}
	}
	asServer(t, svc, func(tx *store.Admin) error { return tx.InsertEntity(context.Background(), e) })
	return e.ID
}

func run(t *testing.T, svc *service.Service, query string, args ...any) {
	t.Helper()
	if _, err := storeOf(svc).DB().Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func scan[T any](t *testing.T, svc *service.Service, query string, args ...any) T {
	t.Helper()
	var v T
	if err := storeOf(svc).DB().QueryRow(query, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

func members(t *testing.T, svc *service.Service, id uuid.UUID) []uuid.UUID {
	t.Helper()
	rows, err := storeOf(svc).DB().Query(`SELECT target_id FROM relations WHERE source_id = ? AND type IN ('in_series', 'in_playlist') ORDER BY position`, id.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, uuid.MustParse(s))
	}
	return out
}

func add(t *testing.T, svc *service.Service, in service.CreateEntityInput) uuid.UUID {
	t.Helper()
	e, err := svc.CreateEntity(userCtx("owner"), in)
	if err != nil {
		t.Fatalf("create %s %q: %v", in.Type, in.Title, err)
	}
	return e.ID
}

func setLock(t *testing.T, svc *service.Service, id uuid.UUID, locked bool) {
	t.Helper()
	if _, err := svc.UpdateEntity(userCtx("owner"), id, service.UpdateEntityInput{Locked: &locked}); err != nil {
		t.Fatal(err)
	}
}
