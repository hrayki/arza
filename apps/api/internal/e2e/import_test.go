package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func importZip(t *testing.T, manifest map[string]any, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	mf, _ := zw.Create("manifest.json")
	if err := json.NewEncoder(mf).Encode(manifest); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImportCannotWriteOrReadOutsideItsFiles(t *testing.T) {
	svc, dir := newTestService(t)
	if err := svc.EnsureDevAccount(context.Background(), "owner", "arza-dev-password"); err != nil {
		t.Fatal(err)
	}
	uctx := userCtx("owner")
	secret := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(secret, []byte("not for download"), 0o600); err != nil {
		t.Fatal(err)
	}

	good, traversing, storeKey := uuid.New(), uuid.New(), uuid.New()
	goodKey := "files/" + good.String() + "/original.txt"
	file := func(id uuid.UUID, key string) map[string]any {
		return map[string]any{
			"id": id, "type": "file", "title": "f.txt", "properties": map[string]any{}, "version": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			"metadata": map[string]any{"key": key, "mime": "text/plain"},
		}
	}
	data := importZip(t,
		map[string]any{"version": 2, "entities": []any{
			file(good, goodKey),
			file(traversing, "../secret.txt"),
			file(storeKey, "snapshots/latest.db"),
		}},
		map[string]string{
			"blobs/" + goodKey:           "kept",
			"blobs/../../escaped.txt":    "written outside the data directory",
			"blobs/../bin/arza":          "a binary the launcher would run",
			"blobs/snapshots/planted.db": "a snapshot the next boot would restore",
		})

	if _, err := svc.ImportZip(aiCtx("Some client"), bytes.NewReader(data), int64(len(data))); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("an AI client could import: %v", err)
	}
	n, err := svc.ImportZip(uctx, bytes.NewReader(data), int64(len(data)))
	if err != nil || n != 3 {
		t.Fatalf("import: n=%d err=%v", n, err)
	}

	for _, p := range []string{filepath.Join(dir, "..", "escaped.txt"), filepath.Join(dir, "escaped.txt"), filepath.Join(dir, "bin", "arza"), filepath.Join(dir, "files", "snapshots", "planted.db")} {
		if _, err := os.Stat(p); err == nil {
			t.Fatalf("import wrote %s", p)
		}
	}
	if blob, err := svc.FileVariant(uctx, good, "original"); err != nil {
		t.Fatalf("the real file didn't come through: %v", err)
	} else {
		blob.Body.Close()
	}
	for name, id := range map[string]uuid.UUID{"a path outside the files": traversing, "another key in the store": storeKey} {
		if blob, err := svc.FileVariant(uctx, id, "original"); err == nil {
			blob.Body.Close()
			t.Fatalf("an imported file pointing at %s can be downloaded", name)
		}
	}
}

func TestExportWithRemovedTypesAndFieldsImportsTheRest(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	account, transaction, workout := uuid.New(), uuid.New(), uuid.New()
	receipt, note, bill := uuid.New(), uuid.New(), uuid.New()
	key := "files/" + receipt.String() + "/original.txt"
	item := func(id uuid.UUID, typ, title string, props, metadata map[string]any) map[string]any {
		return map[string]any{
			"id": id, "type": typ, "title": title, "properties": props, "metadata": metadata, "version": 1,
			"created_at": "2026-06-01T00:00:00Z", "updated_at": "2026-06-01T00:00:00Z",
		}
	}
	link := func(source, target uuid.UUID) map[string]any {
		return map[string]any{"id": uuid.New(), "source_id": source, "target_id": target, "type": "attached_to", "created_at": "2026-06-01T00:00:00Z"}
	}
	none := map[string]any{}
	data := importZip(t, map[string]any{
		"version": 3,
		"entities": []any{
			item(account, "money_account", "Checking", map[string]any{"currency": "EUR"}, none),
			item(transaction, "transaction", "Groceries", map[string]any{"amount": 12.5, "account": account, "receipt": receipt}, none),
			item(workout, "workout", "Run", map[string]any{"sets": []any{map[string]any{"exercise": "Run"}}}, none),
			item(receipt, "file", "receipt.txt", none, map[string]any{"key": key, "mime": "text/plain"}),
			item(note, "note", "June plan", map[string]any{"pinned": true}, none),
			item(bill, "event", "Rent", map[string]any{
				"all_day": true, "start_date": "2026-06-01", "end_date": "2026-06-01", "repeat": "monthly", "repeat_every": 1,
				"cost": 900, "currency": "EUR", "subscription": true,
			}, none),
		},
		"relations": []any{link(receipt, transaction), link(note, workout), link(receipt, note)},
		"settings":  map[string]any{"currency": "EUR", "weight_unit": "kg", "theme": "dark"},
	}, map[string]string{"blobs/" + key: "oat milk"})

	n, err := svc.ImportZip(ctx, bytes.NewReader(data), int64(len(data)))
	if err != nil || n != 3 {
		t.Fatalf("imported %d items, want the file, the note and the event: %v", n, err)
	}
	if got := readVariant(t, svc, ctx, receipt, "content"); string(got) != "oat milk" {
		t.Fatalf("the file attached to a transaction holds %q", got)
	}
	rels, err := svc.ListRelations(ctx, receipt)
	if err != nil || len(rels) != 1 || rels[0].TargetID != note {
		t.Fatalf("the file's links: %+v %v, want only the note", rels, err)
	}
	e, err := svc.GetEntity(ctx, bill)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"all_day": true, "start_date": "2026-06-01", "end_date": "2026-06-01", "repeat": "monthly", "repeat_every": 1.0}
	if !maps.Equal(e.Properties, want) {
		t.Fatalf("the event holds %v, want %v", e.Properties, want)
	}
}
