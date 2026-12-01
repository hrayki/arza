package e2e

import (
	"testing"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func TestSeriesOrderingSameTypeValidationAndUndo(t *testing.T) {
	h, _ := newOwnerServer(t)
	ctx := userCtx("dev")

	b1, err := h.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "book", Title: "A Game of Thrones", Properties: map[string]any{"status": "done"},
	})
	if err != nil {
		t.Fatal(err)
	}
	b2, err := h.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "book", Title: "A Clash of Kings", Properties: map[string]any{"status": "in_progress"},
	})
	if err != nil {
		t.Fatal(err)
	}
	m1, err := h.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "movie", Title: "The Curse of the Black Pearl",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := h.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "series", Title: "No kind",
	}); err == nil {
		t.Fatal("expected missing series kind to be rejected")
	}

	ser, err := h.svc.CreateEntity(ctx, service.CreateEntityInput{
		Type: "series", Title: "A Song of Ice and Fire",
		Properties: map[string]any{"kind": "book", "collapse": true},
	})
	if err != nil {
		t.Fatalf("create series: %v", err)
	}

	if _, err := h.svc.SetSeriesItems(ctx, ser.ID, []service.SeriesEntryInput{{ID: m1.ID}}); err == nil {
		t.Fatal("expected movie inside book series to be rejected")
	}

	p1, p2 := 1.0, 2.0
	detail, err := h.svc.SetSeriesItems(ctx, ser.ID, []service.SeriesEntryInput{
		{ID: b1.ID, Position: &p1, Label: "Book 1"},
		{ID: b2.ID, Position: &p2, Label: "Book 2"},
	})
	if err != nil {
		t.Fatalf("set series items: %v", err)
	}
	if detail.Total != 2 || detail.Done != 1 || !detail.Collapse {
		t.Fatalf("unexpected series detail: total=%d done=%d collapse=%v", detail.Total, detail.Done, detail.Collapse)
	}

	ctxs, err := h.svc.EntitySeries(ctx, b2.ID)
	if err != nil || len(ctxs) != 1 {
		t.Fatalf("expected 1 series context for b2, got %+v (err=%v)", ctxs, err)
	}
	if ctxs[0].Prev == nil || ctxs[0].Prev.Item.ID != b1.ID || ctxs[0].Next != nil || ctxs[0].Label != "Book 2" {
		t.Fatalf("unexpected prev/next: %+v", ctxs[0])
	}

	if _, err := h.svc.SetSeriesItems(ctx, ser.ID, []service.SeriesEntryInput{{ID: b1.ID, Position: &p1, Label: "Vol. 1"}}); err != nil {
		t.Fatal(err)
	}
	acts, err := h.svc.ListActivity(ctx, &ser.ID, "", 5, 0)
	if err != nil || len(acts) == 0 {
		t.Fatalf("expected activity for series update, got %+v (err=%v)", acts, err)
	}
	if err := h.svc.UndoActivity(ctx, acts[0].ID); err != nil {
		t.Fatalf("undo series update: %v", err)
	}
	restored, err := h.svc.GetSeries(ctx, ser.ID)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Total != 2 || restored.Items[1].Item.ID != b2.ID || restored.Items[1].Label != "Book 2" {
		t.Fatalf("undo did not restore series items/labels: %+v", restored.Items)
	}

	list, err := h.svc.ListSeries(ctx, "book")
	if err != nil || len(list) != 1 || list[0].Series.ID != ser.ID {
		t.Fatalf("expected 1 book series, got %+v (err=%v)", list, err)
	}
	movies, err := h.svc.ListSeries(ctx, "movie")
	if err != nil || len(movies) != 0 {
		t.Fatalf("expected 0 movie series, got %+v (err=%v)", movies, err)
	}
}
