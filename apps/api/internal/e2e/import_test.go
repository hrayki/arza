package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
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

func leftOut(res *service.ImportResult) string {
	var parts []string
	for _, l := range res.LeftOut {
		parts = append(parts, fmt.Sprintf("%d %s", l.Count, l.What))
	}
	return strings.Join(parts, "; ")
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
		map[string]any{"version": 3, "entities": []any{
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

	if _, err := svc.ImportZip(aiCtx("Some client"), bytes.NewReader(data)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("an AI client could import: %v", err)
	}
	res, err := svc.ImportZip(uctx, bytes.NewReader(data))
	if err != nil || res.Imported != 3 || leftOut(res) != "2 files without content, because the export doesn't have it" {
		t.Fatalf("import: %+v err=%v", res, err)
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

	res, err := svc.ImportZip(ctx, bytes.NewReader(data))
	want := "3 items of a kind this version doesn't have; 3 properties that made no sense; 2 links between items that aren't both here"
	if err != nil || res.Imported != 3 || leftOut(res) != want {
		t.Fatalf("imported %+v, want the file, the note and the event: %v", res, err)
	}
	if set, err := svc.GetSettings(ctx); err != nil || set.Theme != service.ThemeDark {
		t.Fatalf("the settings: %+v %v, want the dark theme", set, err)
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
	kept := map[string]any{"all_day": true, "start_date": "2026-06-01", "end_date": "2026-06-01", "repeat": "monthly", "repeat_every": 1.0}
	if !maps.Equal(e.Properties, kept) {
		t.Fatalf("the event holds %v, want %v", e.Properties, kept)
	}
}

func TestImportDropsOnlyWhatIsWrong(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	ids := map[string]uuid.UUID{}
	item := func(name, typ string, parent string, props, metadata any) map[string]any {
		if _, ok := ids[name]; !ok {
			ids[name] = uuid.New()
		}
		e := map[string]any{"id": ids[name], "type": typ, "title": name, "properties": props, "metadata": metadata, "version": 1,
			"created_at": "2026-06-01T00:00:00Z", "updated_at": "2026-06-01T00:00:00Z"}
		if parent != "" {
			if _, ok := ids[parent]; !ok {
				ids[parent] = uuid.New()
			}
			e["parent_id"] = ids[parent]
		}
		return e
	}
	none := map[string]any{}
	badDate := item("dated", "note", "", none, none)
	badDate["created_at"], badDate["body"] = "yesterday", "kept"
	manifest := map[string]any{"version": 3,
		"entities": []any{
			item("short start", "event", "", map[string]any{"start": "now", "repeat": "daily", "repeat_until": "2026-07-01"}, none),
			item("odd task", "task", "", map[string]any{"due_date": "2026-06-05", "priority": "urgent", "repeat": "daily", "done": "no"}, none),
			item("book", "book", "", map[string]any{"status": "reading"}, map[string]any{"authors": "Terry Pratchett", "genres": []any{"Fantasy", 7}, "year": map[string]any{}, "overview": "A story", "provider": "openlibrary", "provider_id": "OL1W"}),
			item("listed", "note", "", []any{"not", "an object"}, "nor this"),
			item("listed", "note", "", none, none),
			item("left", "folder", "right", none, none),
			item("right", "folder", "left", none, none),
			item("lost", "note", "a folder the export lacks", none, none),
			item("episode", "episode", "a show the export lacks", none, none),
			item("saga", "series", "", map[string]any{"kind": "book"}, none),
			map[string]any{"type": "note", "title": "no id"},
			badDate,
		},
		"relations": []any{
			map[string]any{"id": uuid.New(), "source_id": ids["saga"], "target_id": ids["book"], "type": "in_series", "position": 2, "created_at": "2026-06-01T00:00:00Z"},
			map[string]any{"id": uuid.New(), "source_id": ids["saga"], "target_id": ids["dated"], "type": "in_series", "created_at": "2026-06-01T00:00:00Z"},
		},
		"settings": map[string]any{"theme": "purple", "storage_mode": "local"},
	}
	res, err := svc.ImportZip(ctx, bytes.NewReader(importZip(t, manifest, nil)))
	if err != nil {
		t.Fatal(err)
	}
	want := "2 damaged items; 1 episodes whose show isn't in the export; 1 items moved to the top and locked, because their folder isn't in the export; " +
		"3 properties that made no sense; 6 details that made no sense; 1 links between items that aren't both here; 1 settings that made no sense"
	if res.Imported != 9 || leftOut(res) != want {
		t.Errorf("imported %d, left out %s\nwant %s", res.Imported, leftOut(res), want)
	}
	get := func(name string) *domain.Entity {
		t.Helper()
		e, err := svc.GetEntity(ctx, ids[name])
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return e
	}
	if task := get("odd task"); !maps.Equal(task.Properties, map[string]any{"due_date": "2026-06-05", "repeat": "daily", "repeat_every": 1.0}) {
		t.Errorf("the task holds %v", task.Properties)
	}
	book := get("book")
	if book.Properties["status"] != "in_progress" || book.Metadata["authors"] != nil || book.Metadata["genres"] != nil || book.Metadata["year"] != nil || book.Metadata["overview"] != "A story" {
		t.Errorf("the book holds %v and %v", book.Properties, book.Metadata)
	}
	if note := get("dated"); note.Body == nil || *note.Body != "kept" || note.CreatedAt.IsZero() {
		t.Errorf("a note with a wrong date: %+v", note)
	}
	if left, right := get("left"), get("right"); (left.ParentID == nil) == (right.ParentID == nil) {
		t.Errorf("folders inside each other: %v and %v", left.ParentID, right.ParentID)
	}
	if lost := get("lost"); lost.ParentID != nil || !lost.Locked {
		t.Errorf("an item whose folder is missing: parent %v, locked %v", lost.ParentID, lost.Locked)
	}
	if known, err := everything(svc).FindByExternalID(ctx, "openlibrary", "OL1W"); err != nil || known == nil || known.ID != ids["book"] {
		t.Errorf("the catalogs don't know the book is here: %v %v", known, err)
	}
	if _, err := svc.ListSchedule(ctx, "", "", ""); err != nil {
		t.Errorf("the schedule: %v", err)
	}
	fixed := map[string]any{"start": "2026-06-01T10:00:00Z"}
	if _, err := svc.UpdateEntity(ctx, ids["short start"], service.UpdateEntityInput{Properties: fixed}); err != nil {
		t.Errorf("an event imported without its start can't be repaired: %v", err)
	}
}

func TestExportNamesTheFilesItCouldNotRead(t *testing.T) {
	svc, dir := newTestService(t)
	ctx := userCtx("owner")
	for _, name := range []string{"here.txt", "gone.txt"} {
		if _, _, err := svc.UploadFile(ctx, name, "text/plain", strings.NewReader(name), int64(len(name)), nil); err != nil {
			t.Fatal(err)
		}
	}
	gone := scan[string](t, svc, `SELECT json_extract(metadata, '$.key') FROM entities WHERE title = 'gone.txt'`)
	if err := os.Remove(filepath.Join(dir, "files", gone)); err != nil {
		t.Fatal(err)
	}
	for name, export := range map[string]func(context.Context, io.Writer) error{"backup": svc.ExportZip, "readable": svc.ExportReadableZip} {
		var buf bytes.Buffer
		if err := export(ctx, &buf); err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			t.Fatal(err)
		}
		f, err := zr.Open("MISSING.txt")
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text, _ := io.ReadAll(f)
		if !strings.Contains(string(text), "gone.txt") || strings.Contains(string(text), "here.txt") {
			t.Errorf("%s says %q", name, text)
		}
	}
}
