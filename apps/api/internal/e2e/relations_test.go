package e2e

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func lastActivity(t *testing.T, svc *service.Service, ctx context.Context, id *uuid.UUID) domain.Activity {
	t.Helper()
	acts, err := svc.ListActivity(ctx, domain.ActivityFilter{EntityID: id}, 1, 0)
	if err != nil || len(acts) == 0 {
		t.Fatalf("no activity: %v", err)
	}
	return acts[0]
}

func TestLinksPlaylistsAndSettingsCanBeUndone(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	note, _ := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Trip"})
	book, _ := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Guide"})

	var ve *domain.ValidationError
	if err := svc.LinkEntities(ctx, note.ID, uuid.New(), ""); !errors.As(err, &ve) {
		t.Fatalf("link to an id that doesn't exist: %v", err)
	}
	if err := svc.LinkEntities(ctx, note.ID, book.ID, "read first"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ctx, lastActivity(t, svc, ctx, &note.ID).ID); err != nil {
		t.Fatal(err)
	}
	if rels, _ := svc.ListRelations(ctx, note.ID); len(rels) != 0 {
		t.Fatalf("undoing a link left %d links", len(rels))
	}
	if err := svc.LinkEntities(ctx, note.ID, book.ID, "read first"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UnlinkEntities(ctx, note.ID, book.ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ctx, lastActivity(t, svc, ctx, &note.ID).ID); err != nil {
		t.Fatal(err)
	}
	if rels, _ := svc.ListRelations(ctx, note.ID); len(rels) != 1 || rels[0].Label != "read first" {
		t.Fatalf("undoing an unlink: %+v", rels)
	}

	list, _ := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "playlist", Title: "Mix"})
	var tracks []uuid.UUID
	for _, title := range []string{"One", "Two", "Three"} {
		tracks = append(tracks, newTrack(t, svc, title))
	}
	if err := svc.SetPlaylistTracks(ctx, list.ID, []uuid.UUID{tracks[0], uuid.New()}); !errors.As(err, &ve) {
		t.Fatalf("a playlist with an unknown track: %v", err)
	}
	if err := svc.SetPlaylistTracks(ctx, list.ID, []uuid.UUID{tracks[2], tracks[0]}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetPlaylistTracks(ctx, list.ID, []uuid.UUID{tracks[1]}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ctx, lastActivity(t, svc, ctx, &list.ID).ID); err != nil {
		t.Fatal(err)
	}
	got := members(t, svc, list.ID)
	if !slices.Equal(got, []uuid.UUID{tracks[2], tracks[0]}) {
		t.Fatalf("undo brought back %v", got)
	}

	if err := svc.UpdateSettings(ctx, service.SettingsChange{Theme: new(service.ThemeDark)}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateSettings(ctx, service.SettingsChange{Theme: new(service.ThemeLight)}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ctx, lastActivity(t, svc, ctx, nil).ID); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.GetSettings(ctx); err != nil || got.Theme != service.ThemeDark {
		t.Fatalf("undoing a setting left %+v %v", got, err)
	}
}

func TestATrackListRecordedByVersion050IsBroughtBack(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	list := add(t, svc, service.CreateEntityInput{Type: "playlist", Title: "Mix"})
	one, two := newTrack(t, svc, "One"), newTrack(t, svc, "Two")
	if err := svc.SetPlaylistTracks(ctx, list, []uuid.UUID{two}); err != nil {
		t.Fatal(err)
	}
	change := lastActivity(t, svc, ctx, &list).ID
	run(t, svc, `UPDATE activity SET changes_json = json_set(changes_json, '$.tracks_before', json_array(?, ?)) WHERE id = ?`, two.String(), one.String(), change.String())
	if err := svc.UndoActivity(ctx, change); err != nil {
		t.Fatal(err)
	}
	if got := members(t, svc, list); !slices.Equal(got, []uuid.UUID{two, one}) {
		t.Fatalf("undo brought back %v", got)
	}
}
