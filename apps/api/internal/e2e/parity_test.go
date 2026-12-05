package e2e

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func makeTestPNG(w, h int, grad bool) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if grad {
				img.Set(x, y, color.RGBA{R: uint8((x * 255) / max(1, w-1)), G: uint8((y * 255) / max(1, h-1)), B: 120, A: 255})
			} else {
				v := uint8(20)
				if (x/4+y/4)%2 == 0 {
					v = 230
				}
				img.Set(x, y, color.RGBA{R: v, G: 40, B: 255 - v, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestReadableExportArchive(t *testing.T) {
	o, cookies := newOwnerServer(t)
	ctx := userCtx("dev")

	folder, err := o.svc.CreateEntity(ctx, service.CreateEntityInput{Type: "folder", Title: "Journal"})
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	body := "Hello **world**\nLine two"
	if _, err := o.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "note", Title: "Trip Notes", Body: &body, ParentID: &folder.ID,
		Properties: map[string]any{"pinned": true},
	}); err != nil {
		t.Fatalf("create note: %v", err)
	}
	if _, err := o.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "event", Title: "Dentist",
		Properties: map[string]any{"start": "2026-12-10T10:00:00Z", "end": "2026-12-10T11:00:00Z", "location": "Clinic"},
	}); err != nil {
		t.Fatalf("create event: %v", err)
	}
	if _, err := o.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "task", Title: "Renew passport",
		Properties: map[string]any{"due_date": "2026-12-20", "priority": "high"},
	}); err != nil {
		t.Fatalf("create task: %v", err)
	}
	pngData := makeTestPNG(24, 16, true)
	photos, err := o.svc.Store().Q().BuiltinFolder(ctx, "photos")
	if err != nil {
		t.Fatalf("photos folder: %v", err)
	}
	if _, _, err := o.svc.UploadFile(ctx, "sunset.png", "image/png", bytes.NewReader(pngData), int64(len(pngData)), &photos.ID); err != nil {
		t.Fatalf("upload file: %v", err)
	}

	tok, _, err := o.svc.CreateAPIToken(ctx, "ai", "write")
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	if st := o.status(http.MethodGet, "/api/v1/export?format=readable", nil, nil, tok); st != http.StatusForbidden {
		t.Fatalf("AI token reached readable export: status %d", st)
	}

	res := o.do(http.MethodGet, "/api/v1/export?format=readable", nil, cookies, "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("readable export status %d", res.StatusCode)
	}
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	entries := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("open %s: %v", f.Name, err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		entries[f.Name] = string(b)
	}
	if _, ok := entries["README.txt"]; !ok {
		t.Fatalf("missing README.txt in readable export")
	}
	noteContent, ok := entries["notes/Journal/Trip Notes.md"]
	if !ok || !strings.Contains(noteContent, "Hello **world**") || !strings.Contains(noteContent, "pinned: true") {
		t.Fatalf("unexpected note entry: ok=%v content=%q", ok, noteContent)
	}
	if _, ok := entries["files/Photos/sunset.png"]; !ok {
		t.Fatalf("missing files/Photos/sunset.png; got keys %v", keysOf(entries))
	}
	ics, ok := entries["calendar.ics"]
	if !ok || !strings.Contains(ics, "SUMMARY:Dentist") || !strings.Contains(ics, "SUMMARY:Renew passport") {
		t.Fatalf("unexpected calendar.ics: ok=%v ics=%q", ok, ics)
	}
}

func TestPhotosPagingRotateFavouritesAndDuplicates(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("dev")
	if err := svc.EnsureBuiltins(ctx); err != nil {
		t.Fatalf("builtins: %v", err)
	}
	photosRoot, err := svc.Store().Q().BuiltinFolder(ctx, "photos")
	if err != nil {
		t.Fatalf("photos folder: %v", err)
	}
	album, err := svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "file_folder", Title: "Lisbon", ParentID: &photosRoot.ID,
	})
	if err != nil {
		t.Fatalf("create album: %v", err)
	}

	p1Bytes := makeTestPNG(40, 20, true)
	p2Bytes := makeTestPNG(40, 20, true)
	p2Bytes = append(p2Bytes, 0x00)
	p3Bytes := makeTestPNG(32, 32, false)

	f1, _, err := svc.UploadFile(ctx, "one.png", "image/png", bytes.NewReader(p1Bytes), int64(len(p1Bytes)), &album.ID)
	if err != nil {
		t.Fatalf("upload 1: %v", err)
	}
	f2, _, err := svc.UploadFile(ctx, "two.png", "image/png", bytes.NewReader(p2Bytes), int64(len(p2Bytes)), &photosRoot.ID)
	if err != nil {
		t.Fatalf("upload 2: %v", err)
	}
	f3, _, err := svc.UploadFile(ctx, "three.png", "image/png", bytes.NewReader(p3Bytes), int64(len(p3Bytes)), &photosRoot.ID)
	if err != nil {
		t.Fatalf("upload 3: %v", err)
	}
	for _, id := range []domain.Entity{*f1, *f2, *f3} {
		_, _ = svc.ReadFileText(ctx, id.ID, 0, 100)
	}

	if _, err := svc.UpdateEntity(ctx, f1.ID, service.UpdateEntityInput{Properties: map[string]any{"favourite": true}}); err != nil {
		t.Fatalf("favourite photo: %v", err)
	}

	page1, err := svc.ListPhotos(ctx, service.PhotosQuery{Limit: 2})
	if err != nil {
		t.Fatalf("list photos page 1: %v", err)
	}
	if page1.Total != 3 || len(page1.Photos) != 2 || page1.NextCursor == "" {
		t.Fatalf("unexpected page 1: total=%d len=%d cursor=%q", page1.Total, len(page1.Photos), page1.NextCursor)
	}
	page2, err := svc.ListPhotos(ctx, service.PhotosQuery{Limit: 2, Cursor: page1.NextCursor})
	if err != nil {
		t.Fatalf("list photos page 2: %v", err)
	}
	if len(page2.Photos) != 1 || page2.NextCursor != "" {
		t.Fatalf("unexpected page 2: len=%d cursor=%q", len(page2.Photos), page2.NextCursor)
	}

	favs, err := svc.ListPhotos(ctx, service.PhotosQuery{Favourite: true})
	if err != nil || len(favs.Photos) != 1 || favs.Photos[0].ID != f1.ID {
		t.Fatalf("favourite filter failed: err=%v photos=%+v", err, favs)
	}

	dups, err := svc.ListPhotoDuplicates(ctx)
	if err != nil {
		t.Fatalf("list duplicates: %v", err)
	}
	if len(dups) != 1 || len(dups[0].Photos) != 2 {
		t.Fatalf("expected 1 duplicate pair of 2 photos, got %+v", dups)
	}
	if dups[0].Photos[0].ID != f1.ID {
		t.Fatalf("expected favourited photo first in duplicate group, got %s", dups[0].Photos[0].ID)
	}

	beforeKey, _ := f1.Metadata["key"].(string)
	rotated, err := svc.RotatePhoto(ctx, f1.ID, 90)
	if err != nil {
		t.Fatalf("rotate photo: %v", err)
	}
	if rotated.Width != 20 || rotated.Height != 40 {
		t.Fatalf("expected rotated dimensions 20x40, got %dx%d", rotated.Width, rotated.Height)
	}
	after, err := svc.GetEntity(ctx, f1.ID)
	if err != nil {
		t.Fatalf("get rotated: %v", err)
	}
	if after.Metadata["key"] == beforeKey {
		t.Fatalf("expected fresh storage key after rotation to bust immutable cache")
	}
}

func TestEditBodyTrashBacklinksUpNextAndMusicStats(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("dev")
	aiCtx := domain.WithPrincipal(context.Background(), domain.Principal{
		Actor: domain.Actor{Kind: domain.ActorClient, ID: "tok", Label: "Claude"}, CanWrite: true,
	})

	body := "Line A\nLine B\nLine C"
	note, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Plan", Body: &body})
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	if _, err := svc.EditEntityBody(ctx, note.ID, "Line B", "Line B updated", false, "replace"); err != nil {
		t.Fatalf("edit body replace: %v", err)
	}
	updated, err := svc.EditEntityBody(ctx, note.ID, "", "Line D", false, "append")
	if err != nil {
		t.Fatalf("edit body append: %v", err)
	}
	if updated.Body == nil || *updated.Body != "Line A\nLine B updated\nLine C\nLine D" {
		t.Fatalf("unexpected edited body: %q", *updated.Body)
	}

	refBody := "See [Plan](arza:" + note.ID.String() + ") for details."
	refNote, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Index", Body: &refBody})
	if err != nil {
		t.Fatalf("create ref note: %v", err)
	}
	book, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "book", Title: "Dune"})
	if err != nil {
		t.Fatalf("create book: %v", err)
	}
	if err := svc.LinkEntities(ctx, note.ID, book.ID, domain.RelationAttachedTo, "reading notes"); err != nil {
		t.Fatalf("link entities: %v", err)
	}
	links, err := svc.EntityLinks(ctx, note.ID)
	if err != nil {
		t.Fatalf("entity links: %v", err)
	}
	if len(links.Relations) != 1 || links.Relations[0].Item.ID != book.ID {
		t.Fatalf("unexpected relations: %+v", links.Relations)
	}
	if len(links.Backlinks) != 1 || links.Backlinks[0].ID != refNote.ID {
		t.Fatalf("unexpected backlinks: %+v", links.Backlinks)
	}

	lockedNote, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Secret", Locked: true})
	if err != nil {
		t.Fatalf("create locked: %v", err)
	}
	if err := svc.DeleteEntity(ctx, refNote.ID); err != nil {
		t.Fatalf("delete refNote: %v", err)
	}
	if err := svc.DeleteEntity(ctx, lockedNote.ID); err != nil {
		t.Fatalf("delete lockedNote: %v", err)
	}
	aiTrash, err := svc.ListTrash(aiCtx, nil, 50, 0)
	if err != nil {
		t.Fatalf("ai trash: %v", err)
	}
	for _, it := range aiTrash {
		if it.ID == lockedNote.ID {
			t.Fatalf("locked item leaked in AI trash listing")
		}
	}
	if _, err := svc.RestoreEntity(aiCtx, lockedNote.ID); err == nil {
		t.Fatalf("AI should not restore locked item")
	}
	if _, err := svc.RestoreEntity(ctx, refNote.ID); err != nil {
		t.Fatalf("restore refNote: %v", err)
	}

	show, err := svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "show", Title: "Severance", Properties: map[string]any{"status": "in_progress"},
	})
	if err != nil {
		t.Fatalf("create show: %v", err)
	}
	ep1, err := svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "episode", Title: "Good News About Hell", ParentID: &show.ID,
		Properties: map[string]any{"season": 1, "number": 1, "done": false},
	})
	if err != nil {
		t.Fatalf("ep1: %v", err)
	}
	ep2, err := svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "episode", Title: "Half Loop", ParentID: &show.ID,
		Properties: map[string]any{"season": 1, "number": 2, "done": false},
	})
	if err != nil {
		t.Fatalf("ep2: %v", err)
	}
	up, err := svc.UpNext(ctx, false)
	if err != nil || len(up) != 1 || up[0].NextEpisode.ID != ep1.ID {
		t.Fatalf("unexpected up next before watch: err=%v up=%+v", err, up)
	}
	if _, err := svc.SetEpisodeDone(ctx, ep1.ID, true); err != nil {
		t.Fatalf("mark ep1 done: %v", err)
	}
	up, err = svc.UpNext(ctx, false)
	if err != nil || len(up) != 1 || up[0].NextEpisode.ID != ep2.ID || up[0].Watched != 1 {
		t.Fatalf("unexpected up next after watch: err=%v up=%+v", err, up)
	}

	artist, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "artist", Title: "Boards of Canada"})
	if err != nil {
		t.Fatalf("create artist: %v", err)
	}
	track := &domain.Entity{
		ID: domain.NewID(), Type: "track", Title: "Roygbiv",
		Properties: map[string]any{"artist": artist.ID.String(), "duration": 151.0},
		Metadata:   map[string]any{},
	}
	if err := svc.Store().Q().InsertEntity(ctx, track); err != nil {
		t.Fatalf("insert track: %v", err)
	}
	if err := svc.RecordListen(ctx, track.ID, 151); err != nil {
		t.Fatalf("record listen 1: %v", err)
	}
	if err := svc.RecordListen(ctx, track.ID, 151); err != nil {
		t.Fatalf("record listen 2: %v", err)
	}
	stats, err := svc.MusicStats(ctx, 30)
	if err != nil {
		t.Fatalf("music stats: %v", err)
	}
	if stats.TotalPlays != 2 || stats.UniqueTracks != 1 || stats.TrackCounts[track.ID.String()] != 2 || len(stats.TopArtists) != 1 || stats.TopArtists[0].Name != "Boards of Canada" {
		t.Fatalf("unexpected music stats: %+v", stats)
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
