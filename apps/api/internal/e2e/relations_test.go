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
	acts, err := svc.ListActivity(ctx, id, "", 1, 0)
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
	if err := svc.LinkEntities(ctx, note.ID, uuid.New(), "", ""); !errors.As(err, &ve) {
		t.Fatalf("link to an id that doesn't exist: %v", err)
	}
	if err := svc.LinkEntities(ctx, note.ID, book.ID, "", "read first"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ctx, lastActivity(t, svc, ctx, &note.ID).ID); err != nil {
		t.Fatal(err)
	}
	if rels, _ := svc.ListRelations(ctx, note.ID); len(rels) != 0 {
		t.Fatalf("undoing a link left %d links", len(rels))
	}
	if err := svc.LinkEntities(ctx, note.ID, book.ID, "", "read first"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UnlinkEntities(ctx, note.ID, book.ID, ""); err != nil {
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
		tr := &domain.Entity{ID: domain.NewID(), Type: "track", Title: title, Properties: map[string]any{}, Metadata: map[string]any{}}
		if err := svc.Store().Q().InsertEntity(context.Background(), tr); err != nil {
			t.Fatal(err)
		}
		tracks = append(tracks, tr.ID)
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
	got, _ := svc.Store().Q().RelationTargets(context.Background(), list.ID, domain.RelationInPlaylist)
	if !slices.Equal(got, []uuid.UUID{tracks[2], tracks[0]}) {
		t.Fatalf("undo brought back %v", got)
	}

	if err := svc.UpdateSetting(ctx, "currency", "EUR"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateSetting(ctx, "currency", "GBP"); err != nil {
		t.Fatal(err)
	}
	if err := svc.UndoActivity(ctx, lastActivity(t, svc, ctx, nil).ID); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetSettingString(ctx, "currency", ""); got != "EUR" {
		t.Fatalf("undoing a setting left %q", got)
	}
}
