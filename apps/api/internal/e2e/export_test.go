package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for x := range 64 {
		for y := range 48 {
			img.Set(x, y, color.RGBA{uint8(x * 4), uint8(y * 5), 90, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func readVariant(t *testing.T, svc *service.Service, ctx context.Context, id uuid.UUID, variant string) []byte {
	t.Helper()
	blob, err := svc.FileVariant(ctx, id, variant)
	if err != nil {
		t.Fatalf("%s of %s: %v", variant, id, err)
	}
	defer blob.Body.Close()
	b, _ := io.ReadAll(blob.Body)
	return b
}

func TestExportOfARealLibraryImportsWhole(t *testing.T) {
	ctx := userCtx("owner")
	src, _ := newTestService(t)
	if err := src.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	photos, err := everything(src).BuiltinFolder(context.Background(), "photos")
	if err != nil {
		t.Fatal(err)
	}
	pic := pngBytes(t)
	photo, _, err := src.UploadFile(ctx, "beach.png", "image/png", bytes.NewReader(pic), int64(len(pic)), &photos.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.ReadFileText(ctx, photo.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	indexed, _ := src.GetEntity(ctx, photo.ID)
	if indexed.Metadata["thumb"] == nil {
		t.Fatalf("the photo got no thumbnail: %v", indexed.Metadata)
	}
	thumb := readVariant(t, src, ctx, photo.ID, "thumb")

	note, err := src.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Packing list"})
	if err != nil {
		t.Fatal(err)
	}
	trips, err := src.CreateEntity(ctx, service.CreateEntityInput{Type: "folder", Title: "Trips"})
	if err != nil {
		t.Fatal(err)
	}
	lisbon, err := src.CreateEntity(ctx, service.CreateEntityInput{Type: "folder", Title: "Lisbon", ParentID: &trips.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.UpdateEntity(ctx, note.ID, service.UpdateEntityInput{MoveTo: &lisbon.ID}); err != nil {
		t.Fatal(err)
	}
	old, err := src.CreateEntity(ctx, service.CreateEntityInput{Type: "folder", Title: "Old"})
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := src.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Left behind", ParentID: &old.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := storeOf(src).DB().Exec(`UPDATE entities SET deleted_at = updated_at WHERE id = ?`, old.ID.String()); err != nil {
		t.Fatal(err)
	}

	var export bytes.Buffer
	if err := src.ExportZip(ctx, &export); err != nil {
		t.Fatal(err)
	}

	dst, _ := newTestService(t)
	if err := dst.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	res, err := dst.ImportZip(ctx, bytes.NewReader(export.Bytes()))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if res.Imported != 8 || res.AlreadyHere != 0 {
		t.Fatalf("imported %+v, want the photo, two notes, three folders and the built-in ones", res)
	}
	dstPhotos, _ := everything(dst).BuiltinFolder(context.Background(), "photos")
	got, err := dst.GetEntity(ctx, photo.ID)
	if err != nil || got.ParentID == nil || *got.ParentID != dstPhotos.ID {
		t.Fatalf("the photo isn't in this server's Photos folder: %+v %v", got, err)
	}
	if !bytes.Equal(readVariant(t, dst, ctx, photo.ID, "content"), pic) {
		t.Fatal("the photo's content changed")
	}
	if !bytes.Equal(readVariant(t, dst, ctx, photo.ID, "thumb"), thumb) {
		t.Fatal("the photo's thumbnail didn't come along")
	}
	moved, err := dst.GetEntity(ctx, note.ID)
	if err != nil || moved.ParentID == nil || *moved.ParentID != lisbon.ID {
		t.Fatalf("the note isn't in the folder made after it: %+v %v", moved, err)
	}
	left, err := dst.GetEntity(ctx, orphan.ID)
	if err != nil || left.ParentID != nil {
		t.Fatalf("an item whose folder wasn't exported: %+v %v", left, err)
	}

	again, err := dst.ImportZip(ctx, bytes.NewReader(export.Bytes()))
	if err != nil || again.Imported != 0 || again.AlreadyHere != 8 {
		t.Fatalf("importing the same export twice: %+v %v", again, err)
	}
}

func TestALockedPhotosFolderStaysLockedOnAServerThatHasPhotos(t *testing.T) {
	src, _ := newTestService(t)
	dst, _ := newTestService(t)
	ctx := userCtx("owner")
	for _, svc := range []*service.Service{src, dst} {
		if err := svc.EnsureBuiltins(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	photos := func(svc *service.Service) uuid.UUID {
		t.Helper()
		folders, err := svc.ListEntities(ctx, domain.ListFilter{Types: []domain.Type{"file_folder"}, RootOnly: true})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range folders {
			if f.Metadata["builtin"] == "photos" {
				return f.ID
			}
		}
		t.Fatal("no Photos folder")
		return uuid.Nil
	}
	put := func(svc *service.Service, words string) uuid.UUID {
		t.Helper()
		folder := photos(svc)
		e, _, err := svc.UploadFile(ctx, words+".txt", "text/plain", strings.NewReader(words), int64(len(words)), &folder)
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	hidden := put(src, "exported")
	locked := true
	if _, err := src.UpdateEntity(ctx, photos(src), service.UpdateEntityInput{Locked: &locked}); err != nil {
		t.Fatal(err)
	}
	put(dst, "already there")
	var zip bytes.Buffer
	if err := src.ExportZip(ctx, &zip); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.ImportZip(ctx, &zip); err != nil {
		t.Fatalf("import: %v", err)
	}
	if _, err := dst.GetEntity(ctx, hidden); err != nil {
		t.Fatalf("the photo didn't come along: %v", err)
	}
	if _, err := dst.GetEntity(aiCtx("Some client"), hidden); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("an AI client can see a photo that was hidden before the export: %v", err)
	}
}

func TestImportDoesNotOverwriteExistingFiles(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	mine, _, err := svc.UploadFile(ctx, "mine.txt", "text/plain", bytes.NewReader([]byte("my words")), 8, nil)
	if err != nil {
		t.Fatal(err)
	}
	key := mine.Metadata["key"].(string)
	data := importZip(t,
		map[string]any{"version": 3, "entities": []any{map[string]any{
			"id": mine.ID, "type": "file", "title": "mine.txt", "properties": map[string]any{}, "version": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			"metadata": map[string]any{"key": key},
		}}},
		map[string]string{"blobs/" + key: "replaced", "articles/x": "short", "articles/.html": "", "texts/../x.txt": "up"})
	if _, err := svc.ImportZip(ctx, bytes.NewReader(data)); err != nil {
		t.Fatalf("import: %v", err)
	}
	if got := readVariant(t, svc, ctx, mine.ID, "content"); string(got) != "my words" {
		t.Fatalf("an import overwrote an existing file with %q", got)
	}
}

func TestOldExportIsReindexed(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	id := uuid.New()
	key := "files/" + id.String() + "/original.txt"
	data := importZip(t,
		map[string]any{"version": 3, "entities": []any{map[string]any{
			"id": id, "type": "file", "title": "notes.txt", "properties": map[string]any{}, "version": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			"metadata": map[string]any{"key": key, "mime": "text/plain", "indexed": true, "thumb": "files/" + id.String() + "/thumb.jpg"},
		}}},
		map[string]string{"blobs/" + key: "remember the tickets"})
	if _, err := svc.ImportZip(ctx, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	e, err := svc.GetEntity(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if e.Metadata["indexed"] != nil || e.Metadata["thumb"] != nil {
		t.Fatalf("a file whose thumbnail and text weren't exported is marked done: %v", e.Metadata)
	}
	page, err := svc.ReadFileText(ctx, id, 0, 0)
	if err != nil || page.Text != "remember the tickets" {
		t.Fatalf("text after reindex: %+v %v", page, err)
	}
}

func TestPhotosOfAnOldExportKeepTheCamerasClock(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	id := uuid.New()
	key := "files/" + id.String() + "/original.jpg"
	data := importZip(t,
		map[string]any{"version": 3, "settings": map[string]any{"time_zone": "Asia/Tokyo"}, "entities": []any{map[string]any{
			"id": id, "type": "file", "title": "sea.jpg", "properties": map[string]any{}, "version": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			"metadata": map[string]any{"key": key, "kind": "image", "taken_at": time.Date(2021, 6, 10, 12, 0, 0, 0, time.Local).UTC().Format(time.RFC3339)},
		}}},
		map[string]string{"blobs/" + key: "a picture"})
	if _, err := svc.ImportZip(ctx, bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
	e, err := svc.GetEntity(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if e.Metadata["taken_at"] != "2021-06-10T03:00:00.000000000Z" {
		t.Fatalf("a photo taken at noon in Tokyo came back as %v", e.Metadata["taken_at"])
	}
}

var exported = map[string]string{
	"entities":       "id",
	"relations":      "id",
	"external_ids":   "entity_id",
	"file_texts":     "entity_id",
	"article_copies": "entity_id",
	"music_listens":  "id",
	"activity":       "id",
	"notifications":  "id",
	"settings":       "key",
}

var notExported = []string{
	"account", "account_links", "sessions", "login_challenges", "api_tokens", "oauth_clients", "oauth_grants", "push_devices",
	"file_links", "uploads", "stray_blobs", "search_rows", "entities_fts", "entities_trgm",
}

func rowsIn(t *testing.T, svc *service.Service, table, key string) map[string]string {
	t.Helper()
	rows, err := storeOf(svc).DB().Query(`SELECT * FROM ` + table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for rows.Next() {
		cells := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		id, line := "", ""
		for i, name := range columns {
			var fields map[string]any
			if text, ok := cells[i].(string); ok && json.Unmarshal([]byte(text), &fields) == nil {
				cells[i] = fmt.Sprint(fields)
			}
			if name == key {
				id = fmt.Sprint(cells[i])
			}
			line += fmt.Sprintf("%s=%v\n", name, cells[i])
		}
		out[id] = line
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func storedBlobs(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	root := os.DirFS(filepath.Join(dir, "files"))
	if err := fs.WalkDir(root, ".", func(path string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			if e != nil && e.Name() == ".uploads" {
				return fs.SkipDir
			}
			return err
		}
		data, err := fs.ReadFile(root, path)
		out[path] = string(data)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAnExportGivesTheSameLibraryBackOnAnEmptyServer(t *testing.T) {
	lib := buildLibrary(t)
	src := lib.copyOf(t, lib.withSecrets)
	owner := userCtx("dev")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := func(name string) uuid.UUID { return uuid.MustParse(lib.names[name]) }
	must(src.svc.UpdateSettings(owner, service.SettingsChange{TimeZone: new("Europe/Lisbon")}))
	must(src.svc.UpdateSettings(owner, service.SettingsChange{AllowAIUpdates: new(true)}))
	_, err := src.svc.EditText(owner, id("map"), service.FileEditInput{Mode: "append", NewText: "and a river"})
	must(err)
	_, err = src.svc.ReadFileText(owner, id("map"), 0, 10)
	must(err)
	_, err = src.svc.RotatePhoto(owner, id("wave"), 90)
	must(err)
	must(src.svc.Storage().Files().Put(owner, lib.cover, pngBytes(t), "image/jpeg"))

	var export bytes.Buffer
	must(src.svc.ExportZip(owner, &export))
	dst, dir := newTestService(t)
	must(dst.EnsureBuiltins(context.Background()))
	res, err := dst.ImportZip(owner, bytes.NewReader(export.Bytes()))
	must(err)
	if len(res.LeftOut) > 0 || res.AlreadyHere > 0 {
		t.Fatalf("the import left things out: %+v", res)
	}

	for _, table := range column(t, storeOf(dst).DB(), `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name NOT GLOB 'entities_*_*'`) {
		key, compared := exported[table]
		if !compared {
			if !slices.Contains(notExported, table) {
				t.Errorf("table %s is in neither list: does an export carry it?", table)
			}
			continue
		}
		before, after := rowsIn(t, src.svc, table, key), rowsIn(t, dst, table, key)
		if len(before) == 0 {
			t.Errorf("the library has no %s to compare", table)
		}
		for id, row := range before {
			if after[id] != row {
				t.Errorf("%s: was\n%s\nis\n%s", table, row, after[id])
			}
			delete(after, id)
		}
		for _, row := range after {
			t.Errorf("%s: new\n%s", table, row)
		}
	}
	before, after := storedBlobs(t, src.svc.Config().DataDir), storedBlobs(t, dir)
	for key, data := range after {
		if before[key] != data {
			t.Errorf("%s holds something else", key)
		}
	}
	for key := range before {
		if _, ok := after[key]; !ok {
			t.Errorf("%s didn't come along", key)
		}
	}
	hits, err := dst.Search(owner, "zanzibar passport", nil, "", 5)
	if err != nil || len(hits) == 0 || hits[0].ID != id("passport") {
		t.Errorf("search on the new server finds %+v %v", hits, err)
	}
	asServer(t, dst, func(tx *store.Admin) error {
		if _, wrong, err := tx.RepairSearch(context.Background(), uuid.Nil, 10_000); err != nil || wrong > 0 {
			t.Errorf("%d items aren't in the search index as they are: %v", wrong, err)
		}
		return nil
	})
}
