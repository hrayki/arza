package e2e

import (
	"bytes"
	"context"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func newTestService(t *testing.T) (*service.Service, string) {
	t.Helper()
	return newTestServiceWith(t, nil)
}

func newTestServiceWith(t *testing.T, configure func(*config.Config)) (*service.Service, string) {
	t.Helper()
	dir := t.TempDir()
	return openTestService(t, dir, configure), dir
}

func openTestService(t *testing.T, dir string, configure func(*config.Config)) *service.Service {
	t.Helper()
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatalf("open main db: %v", err)
	}
	t.Cleanup(func() { mainDB.Close() })
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatalf("storage new: %v", err)
	}
	cfg := config.Config{DataDir: dir, AllowPrivateNetwork: true}
	if configure != nil {
		configure(&cfg)
	}
	return newService(t, cfg, store.New(mainDB), mgr)
}

func userCtx(username string) context.Context {
	return domain.WithPrincipal(context.Background(), domain.Principal{
		Username: username,
		Actor:    domain.Actor{Kind: domain.ActorUser, ID: username, Label: username},
		CanWrite: true,
	})
}

func aiCtx(label string) context.Context {
	return domain.WithPrincipal(context.Background(), domain.Principal{
		Username: "owner",
		Actor:    domain.Actor{Kind: domain.ActorClient, ID: "mcp-1", Label: label},
		CanWrite: true,
	})
}

func TestFirstAccountInviteFlow(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	inv1, err := svc.CreateSetupInvite(ctx)
	if err != nil {
		t.Fatalf("create invite 1: %v", err)
	}
	inv2, err := svc.CreateSetupInvite(ctx)
	if err != nil {
		t.Fatalf("create invite 2: %v", err)
	}
	sess, acc, err := svc.AcceptSetupInvite(ctx, inv1, "owner", "super-secret-pw", "test")
	if err != nil {
		t.Fatalf("accept invite 1: %v", err)
	}
	if acc.Username != "owner" || sess == "" {
		t.Fatalf("unexpected account/session: %+v", acc)
	}
	if _, _, err := svc.AcceptSetupInvite(ctx, inv2, "attacker", "another-secret", "test"); err != service.ErrLinkExpired {
		t.Fatalf("second invite should fail with ErrLinkExpired, got %v", err)
	}
	if _, err := svc.CreateSetupInvite(ctx); err != service.ErrAlreadyInit {
		t.Fatalf("subsequent CreateSetupInvite should fail with ErrAlreadyInit, got %v", err)
	}
}

func TestLockedFilesHiddenFromAIAndSearchIndexed(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.EnsureDevAccount(context.Background(), "owner", "arza-dev-password"); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	uctx := userCtx("owner")
	actx := aiCtx("Claude")

	secretFolder, err := svc.CreateEntity(uctx, service.CreateEntityInput{
		Type: "file_folder", Title: "Vault", Locked: true,
	})
	if err != nil {
		t.Fatalf("create locked folder: %v", err)
	}
	secretFile, _, err := svc.UploadFile(uctx, "taxes.txt", "text/plain", strings.NewReader("secret tax return 2026"), 22, &secretFolder.ID)
	if err != nil {
		t.Fatalf("upload locked file: %v", err)
	}
	publicFile, _, err := svc.UploadFile(uctx, "lease.txt", "text/plain", strings.NewReader("apartment lease landlord lisbon"), 31, nil)
	if err != nil {
		t.Fatalf("upload public file: %v", err)
	}

	// Ensure extracted text is never exposed in entity metadata.
	if _, leaked := publicFile.Metadata["text"]; leaked {
		t.Fatalf("extracted text leaked into entity metadata")
	}

	// On-demand read indexes and returns text for AI on public file, but hides locked file.
	page, err := svc.ReadFileText(actx, publicFile.ID, 0, 1000)
	if err != nil || !strings.Contains(page.Text, "landlord") {
		t.Fatalf("expected public file text, got %+v err=%v", page, err)
	}
	if _, err := svc.ReadFileText(actx, secretFile.ID, 0, 1000); err != domain.ErrNotFound {
		t.Fatalf("expected locked file hidden from AI, got %v", err)
	}

	// Full-text search finds public file by content, never returns locked file to AI.
	hits, err := svc.Search(actx, "landlord", nil, "", 10)
	if err != nil || len(hits) != 1 || hits[0].ID != publicFile.ID {
		t.Fatalf("expected public file in AI search, got %+v err=%v", hits, err)
	}
	lockedHits, err := svc.Search(actx, "taxes", nil, "", 10)
	if err != nil || len(lockedHits) != 0 {
		t.Fatalf("locked file leaked to AI search: %+v", lockedHits)
	}
}

func TestActivityUndoAndExportImportRoundTrip(t *testing.T) {
	svc1, _ := newTestService(t)
	if err := svc1.EnsureDevAccount(context.Background(), "owner", "arza-dev-password"); err != nil {
		t.Fatalf("seed account: %v", err)
	}
	uctx := userCtx("owner")

	body1 := "initial body"
	note, err := svc1.CreateEntity(uctx, service.CreateEntityInput{
		Type: "note", Title: "Plan 800", Body: &body1,
	})
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	body2 := "changed body"
	if _, err := svc1.UpdateEntity(uctx, note.ID, service.UpdateEntityInput{Body: &body2}); err != nil {
		t.Fatalf("update note: %v", err)
	}
	acts, err := svc1.ListActivity(uctx, domain.ActivityFilter{EntityID: &note.ID}, 10, 0)
	if err != nil || len(acts) < 2 {
		t.Fatalf("expected >=2 activity entries, got %d err=%v", len(acts), err)
	}
	if err := svc1.UndoActivity(uctx, acts[0].ID); err != nil {
		t.Fatalf("undo update: %v", err)
	}
	after, err := svc1.GetEntity(uctx, note.ID)
	if err != nil || after.Body == nil || *after.Body != "initial body" {
		t.Fatalf("undo did not restore body: %+v", after)
	}

	var zipBuf bytes.Buffer
	if err := svc1.ExportZip(uctx, &zipBuf); err != nil {
		t.Fatalf("export zip: %v", err)
	}
	zipBytes := zipBuf.Bytes()

	svc2, _ := newTestService(t)
	if err := svc2.EnsureDevAccount(context.Background(), "owner", "arza-dev-password"); err != nil {
		t.Fatalf("seed account 2: %v", err)
	}
	imported, err := svc2.ImportZip(uctx, bytes.NewReader(zipBytes))
	if err != nil || imported.Imported == 0 {
		t.Fatalf("import zip failed: %+v err=%v", imported, err)
	}
	restored, err := svc2.GetEntity(uctx, note.ID)
	if err != nil || restored.Title != "Plan 800" || restored.Body == nil || *restored.Body != "initial body" {
		t.Fatalf("restored note mismatch: %+v err=%v", restored, err)
	}
}

func TestUndoingAnEventEditLeavesOutFieldsEventsNoLongerHave(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	event, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "event", Title: "Rent",
		Properties: map[string]any{"all_day": true, "start_date": "2026-06-01", "location": "Bank"}})
	if err != nil {
		t.Fatal(err)
	}
	renamed := "Rent, flat 3"
	if _, err := svc.UpdateEntity(ctx, event.ID, service.UpdateEntityInput{Title: &renamed, Properties: map[string]any{"location": nil}}); err != nil {
		t.Fatal(err)
	}
	edit := lastActivity(t, svc, ctx, &event.ID)
	if _, err := storeOf(svc).DB().Exec(`UPDATE activity SET changes_json =
		json_set(changes_json, '$.before.properties.cost', 900, '$.before.properties.currency', 'EUR', '$.before.properties.subscription', json('true'))
		WHERE id = ?`, edit.ID.String()); err != nil {
		t.Fatal(err)
	}

	if err := svc.UndoActivity(ctx, edit.ID); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetEntity(ctx, event.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"all_day": true, "start_date": "2026-06-01", "end_date": "2026-06-01", "location": "Bank"}
	if got.Title != "Rent" || !maps.Equal(got.Properties, want) {
		t.Fatalf("undo left %q with %v, want Rent with %v", got.Title, got.Properties, want)
	}
}
