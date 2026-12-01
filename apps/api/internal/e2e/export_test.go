package e2e

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/service"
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
	photos, err := src.Store().Q().BuiltinFolder(context.Background(), "photos")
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
	if _, err := src.Store().DB().Exec(`UPDATE entities SET deleted_at = updated_at WHERE id = ?`, old.ID.String()); err != nil {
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
	n, err := dst.ImportZip(ctx, bytes.NewReader(export.Bytes()), int64(export.Len()))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if n != 5 {
		t.Fatalf("imported %d items, want the photo, three notes and folders, and the note left behind", n)
	}
	dstPhotos, _ := dst.Store().Q().BuiltinFolder(context.Background(), "photos")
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

	again, err := dst.ImportZip(ctx, bytes.NewReader(export.Bytes()), int64(export.Len()))
	if err != nil || again != 0 {
		t.Fatalf("importing the same export twice: %d %v", again, err)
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
	if _, err := svc.ImportZip(ctx, bytes.NewReader(data), int64(len(data))); err != nil {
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
		map[string]any{"version": 2, "entities": []any{map[string]any{
			"id": id, "type": "file", "title": "notes.txt", "properties": map[string]any{}, "version": 1,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z",
			"metadata": map[string]any{"key": key, "mime": "text/plain", "indexed": true, "thumb": "files/" + id.String() + "/thumb.jpg"},
		}}},
		map[string]string{"blobs/" + key: "remember the tickets"})
	if _, err := svc.ImportZip(ctx, bytes.NewReader(data), int64(len(data))); err != nil {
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
