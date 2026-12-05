package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func gone(t *testing.T, svc *service.Service, ctx context.Context, ids ...uuid.UUID) {
	t.Helper()
	for _, id := range ids {
		if _, err := svc.GetEntity(ctx, id); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s is still live: %v", id, err)
		}
	}
}

func back(t *testing.T, svc *service.Service, ctx context.Context, ids ...uuid.UUID) {
	t.Helper()
	for _, id := range ids {
		if _, err := svc.GetEntity(ctx, id); err != nil {
			t.Fatalf("%s is not back: %v", id, err)
		}
	}
}

func TestDeletingAFolderTrashesItsContentsUntilPurged(t *testing.T) {
	svc, dir := newTestService(t)
	ctx := userCtx("owner")
	trips := folder(t, svc, ctx, "Trips", nil)
	lisbon := folder(t, svc, ctx, "Lisbon", &trips)
	ticket, _, err := svc.UploadFile(ctx, "ticket.txt", "text/plain", strings.NewReader("seat 12A"), 8, &lisbon)
	if err != nil {
		t.Fatal(err)
	}
	blob := filepath.Join(dir, "files", ticket.Metadata["key"].(string))
	if _, err := os.Stat(blob); err != nil {
		t.Fatalf("uploaded file not on disk: %v", err)
	}

	if err := svc.DeleteEntity(ctx, trips); err != nil {
		t.Fatal(err)
	}
	gone(t, svc, ctx, trips, lisbon, ticket.ID)
	acts, err := svc.ListActivity(ctx, &trips, domain.ActionDeleted, 1, 0)
	if err != nil || len(acts) != 1 {
		t.Fatalf("delete activity: %v", err)
	}
	if err := svc.UndoActivity(ctx, acts[0].ID); err != nil {
		t.Fatal(err)
	}
	back(t, svc, ctx, trips, lisbon, ticket.ID)

	if err := svc.DeleteEntity(ctx, trips); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunMaintenance(context.Background(), time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(blob); err != nil {
		t.Fatalf("a file trashed a day ago was purged: %v", err)
	}
	if err := svc.RunMaintenance(context.Background(), time.Now().Add(service.TrashRetention+time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{trips, lisbon, ticket.ID} {
		if _, err := svc.Store().Q().GetEntity(context.Background(), id, true); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("%s is still in the database after the trash window: %v", id, err)
		}
	}
	if _, err := os.Stat(blob); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the purged file is still on disk: %v", err)
	}
}

func TestExpiredUploadIsCleanedUp(t *testing.T) {
	svc, dir := newTestService(t)
	ctx := userCtx("owner")
	up, err := svc.StartUpload(ctx, "film.bin", "application/octet-stream", 3*service.DefaultChunkSize, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.PutUploadPart(ctx, up.ID, 1, strings.NewReader(strings.Repeat("x", service.DefaultChunkSize)), service.DefaultChunkSize); err != nil {
		t.Fatal(err)
	}
	parts := filepath.Join(dir, "files", ".uploads", up.StoreUpload)
	if _, err := os.Stat(parts); err != nil {
		t.Fatalf("parts folder: %v", err)
	}
	if err := svc.RunMaintenance(context.Background(), time.Now().Add(25*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(parts); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an expired upload's parts are still on disk: %v", err)
	}
	if _, err := svc.Store().Q().GetUpload(context.Background(), up.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("an expired upload is still recorded: %v", err)
	}
}

func TestMusicFileReadTwiceIsOneTrackAndLeavesWithItsFile(t *testing.T) {
	if !files.Have("ffmpeg") || !files.Have("ffprobe") {
		t.Skip("needs ffmpeg")
	}
	svc, dir := newTestService(t)
	if err := svc.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx := userCtx("owner")
	music, err := svc.Store().Q().BuiltinFolder(context.Background(), "music")
	if err != nil {
		t.Fatal(err)
	}
	song := filepath.Join(dir, "song.mp3")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "sine=duration=1", "-metadata", "title=Morning",
		"-metadata", "artist=Some Band", song).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	f, err := os.Open(song)
	if err != nil {
		t.Fatal(err)
	}
	st, _ := f.Stat()
	file, _, err := svc.UploadFile(ctx, "song.mp3", "audio/mpeg", f, st.Size(), &music.ID)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	ai := aiCtx("client")
	for range 3 {
		if _, err := svc.ReadFileText(ai, file.ID, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	tracks, err := svc.Store().Q().TracksOfFile(context.Background(), file.ID, false)
	if err != nil || len(tracks) != 1 {
		t.Fatalf("%d tracks for one file: %v", len(tracks), err)
	}
	if err := svc.DeleteEntity(ctx, file.ID); err != nil {
		t.Fatal(err)
	}
	gone(t, svc, ctx, tracks[0])
}

func TestAddingATrashedTitleRestoresIt(t *testing.T) {
	svc, _ := newTestService(t)
	uctx := userCtx("owner")
	q := svc.Store().Q()
	body := ""
	show := &domain.Entity{ID: domain.NewID(), Type: "show", Title: "Severance", Body: &body,
		Properties: map[string]any{"status": "in_progress"}, Metadata: map[string]any{"provider": "tvmaze", "provider_id": "44933"}}
	if err := q.InsertEntity(context.Background(), show); err != nil {
		t.Fatal(err)
	}
	if err := q.SetExternalID(context.Background(), show.ID, "tvmaze", "44933"); err != nil {
		t.Fatal(err)
	}
	ep := &domain.Entity{ID: domain.NewID(), Type: "episode", Title: "Good News About Hell", Body: &body, ParentID: &show.ID,
		Properties: map[string]any{"season": 1.0, "number": 1.0, "done": true}, Metadata: map[string]any{}}
	if err := q.InsertEntity(context.Background(), ep); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteEntity(uctx, show.ID); err != nil {
		t.Fatal(err)
	}

	e, outcome, err := svc.AddCatalogTitle(uctx, "show", "44933", "")
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != show.ID || outcome != service.TitleRestored {
		t.Fatalf("got %s (%s), want the trashed show back", e.ID, outcome)
	}
	if _, err := svc.GetEntity(uctx, ep.ID); err != nil {
		t.Fatalf("the show came back without its episodes: %v", err)
	}
	if _, outcome, err := svc.AddCatalogTitle(uctx, "show", "44933", ""); err != nil || outcome != service.TitleExisting {
		t.Fatalf("adding it again: %s %v", outcome, err)
	}
}
