package e2e

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func folder(t *testing.T, svc *service.Service, ctx context.Context, title string, parent *uuid.UUID) uuid.UUID {
	t.Helper()
	e, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "file_folder", Title: title, ParentID: parent})
	if err != nil {
		t.Fatalf("create %s: %v", title, err)
	}
	return e.ID
}

func TestFolderCannotMoveIntoItsOwnFolders(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	a := folder(t, svc, ctx, "A", nil)
	b := folder(t, svc, ctx, "B", &a)
	c := folder(t, svc, ctx, "C", &b)

	var ve *domain.ValidationError
	if _, err := svc.UpdateEntity(ctx, a, service.UpdateEntityInput{MoveTo: &c}); !errors.As(err, &ve) {
		t.Fatalf("moving A into its grandchild C: %v", err)
	}

	if _, err := svc.UpdateEntity(ctx, b, service.UpdateEntityInput{ClearParent: true}); err != nil {
		t.Fatal(err)
	}
	moveB, err := svc.ListActivity(ctx, &b, "", 1, 0)
	if err != nil || len(moveB) != 1 {
		t.Fatalf("activity: %v", err)
	}
	if _, err := svc.UpdateEntity(ctx, a, service.UpdateEntityInput{MoveTo: &c}); err != nil {
		t.Fatalf("A into C once C is no longer under A: %v", err)
	}
	if err := svc.UndoActivity(ctx, moveB[0].ID); !errors.As(err, &ve) {
		t.Fatalf("undo that would put B back under A, now under B: %v", err)
	}
}

func TestFolderCycleFromOldDataDoesNotHang(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	a := folder(t, svc, ctx, "A", nil)
	b := folder(t, svc, ctx, "B", &a)
	inside := folder(t, svc, ctx, "inside", &b)
	if _, err := storeOf(svc).DB().Exec(`UPDATE entities SET parent_id = ?, locked = 1 WHERE id = ?`, b.String(), a.String()); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		ai := aiCtx("client")
		if _, err := svc.GetEntity(ai, inside); !errors.Is(err, domain.ErrNotFound) {
			done <- errors.New("an item inside a locked cycle is visible to AI clients")
			return
		}
		_, err := svc.ListEntities(ai, store.ListFilter{Types: []string{"file_folder"}})
		if err == nil {
			_, err = svc.Search(ai, "inside", nil, 10)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("queries over a folder cycle never finished")
	}
}
