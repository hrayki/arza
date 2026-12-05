package e2e

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func TestUpNextFollowsSeriesOrder(t *testing.T) {
	o, cookies := newOwnerServer(t)
	svc, ctx, ai := o.svc, userCtx("dev"), aiCtx("Claude")
	item := func(typ, title, status string, locked bool) uuid.UUID {
		t.Helper()
		e, err := svc.CreateEntity(ctx, service.CreateEntityInput{
			Type: typ, Title: title, Properties: map[string]any{"status": status}, Locked: locked,
		})
		if err != nil {
			t.Fatalf("create %s: %v", title, err)
		}
		return e.ID
	}
	episodes := func(show uuid.UUID, done ...bool) {
		t.Helper()
		for i, d := range done {
			if _, err := svc.CreateEntity(ctx, service.CreateEntityInput{
				Type: "episode", Title: "Episode", ParentID: &show,
				Properties: map[string]any{"season": 1, "number": i + 1, "done": d},
			}); err != nil {
				t.Fatalf("episode: %v", err)
			}
		}
	}
	series := func(kind, title string, members ...uuid.UUID) uuid.UUID {
		t.Helper()
		ser, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "series", Title: title, Properties: map[string]any{"kind": kind}})
		if err != nil {
			t.Fatal(err)
		}
		s := ser.ID
		entries := make([]service.SeriesEntryInput, 0, len(members))
		for _, m := range members {
			entries = append(entries, service.SeriesEntryInput{ID: m})
		}
		if _, err := svc.SetSeriesItems(ctx, s, entries); err != nil {
			t.Fatalf("series %s: %v", title, err)
		}
		return s
	}

	mort := item("book", "Mort", "done", false)
	sourcery := item("book", "Sourcery", "want", true)
	wyrd := item("book", "Wyrd Sisters", "want", false)
	discworld := series("book", "Discworld", mort, sourcery, wyrd)
	series("book", "Unstarted", item("book", "One", "want", false), item("book", "Two", "want", false))

	first := item("show", "First season", "done", false)
	episodes(first, true, true)
	second := item("show", "Second season", "in_progress", false)
	episodes(second, true, false)
	third := item("show", "Third season", "in_progress", false)
	episodes(third, true, false)
	series("show", "The Expanse", first, second, third)
	alone := item("show", "Alone", "in_progress", false)
	episodes(alone, false, false)

	find := func(list []service.UpNextItem, id uuid.UUID) *service.UpNextItem {
		for i := range list {
			if list[i].Item.ID == id {
				return &list[i]
			}
		}
		return nil
	}

	all, err := svc.UpNext(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("owner's Up next has %d entries, want Sourcery, Second season and Alone: %+v", len(all), all)
	}
	book := find(all, sourcery)
	if book == nil || book.NextEpisode != nil || book.Series == nil || book.Series.ID != discworld || book.Series.Position != 2 || book.Series.Done != 1 || book.Series.Total != 3 {
		t.Fatalf("Sourcery isn't next in Discworld, 1 of 3 done: %+v", book)
	}
	show := find(all, second)
	if show == nil || show.NextEpisode == nil || show.Series == nil || show.Series.Done != 1 || show.Series.Total != 3 {
		t.Fatalf("Second season isn't next in The Expanse with its episode: %+v", show)
	}
	if find(all, third) != nil || find(all, wyrd) != nil {
		t.Fatalf("a member behind the current one is in Up next: %+v", all)
	}
	if solo := find(all, alone); solo == nil || solo.Series != nil {
		t.Fatalf("a show in no series changed: %+v", solo)
	}

	res := o.do(http.MethodGet, "/api/v1/media/up-next", nil, cookies, "")
	var plain []map[string]any
	if err := json.NewDecoder(res.Body).Decode(&plain); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if len(plain) != 2 {
		t.Fatalf("the default response has %d entries, want the two with an episode", len(plain))
	}
	for _, u := range plain {
		if u["next_episode"] == nil {
			t.Fatalf("an entry without next_episode reached an old client: %+v", u)
		}
	}

	seen, err := svc.UpNext(ai, true)
	if err != nil {
		t.Fatal(err)
	}
	if find(seen, sourcery) != nil {
		t.Fatalf("the locked book reached an AI")
	}
	next := find(seen, wyrd)
	if next == nil || next.Series == nil || next.Series.Done != 1 || next.Series.Total != 2 {
		t.Fatalf("an AI should see Wyrd Sisters next, 1 of the 2 it can see done: %+v", next)
	}
}
