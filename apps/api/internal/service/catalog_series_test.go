package service

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func TestAnAddedTitleIsFiledUnderItsCatalogSeries(t *testing.T) {
	dir := t.TempDir()
	mainDB, err := db.Open(filepath.Join(dir, "arza.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer mainDB.Close()
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	s := New(config.Config{DataDir: dir}, store.New(mainDB), mgr, live.NewHub(), nil)
	owner := domain.WithPrincipal(context.Background(), domain.Principal{
		Username: "owner", Actor: domain.Actor{Kind: domain.ActorUser, ID: "owner", Label: "owner"}, CanWrite: true,
	})
	ai := domain.WithPrincipal(context.Background(), domain.Principal{
		Username: "owner", Actor: domain.Actor{Kind: domain.ActorClient, ID: "mcp-1", Label: "Claude"}, CanWrite: true,
	})

	added := func(ctx context.Context, title, series, seriesID, position string) *domain.Entity {
		t.Helper()
		body := ""
		md := map[string]any{"provider": "openlibrary"}
		if series != "" {
			md["series"], md["series_id"], md["series_position"] = series, seriesID, position
		}
		e := &domain.Entity{ID: domain.NewID(), Type: "book", Title: title, Body: &body, Properties: map[string]any{"status": "want"}, Metadata: md}
		if err := s.library.Change(access.AsServer(ctx), func(tx *store.Tx) error { return tx.InsertEntity(ctx, e) }); err != nil {
			t.Fatal(err)
		}
		if _, err := s.fileUnderCatalogSeries(ctx, e); err != nil {
			t.Fatalf("file %s: %v", title, err)
		}
		return e
	}
	shelf := func(ctx context.Context) map[string]string {
		t.Helper()
		list, err := s.ListSeries(ctx, "book")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, ser := range list {
			var members []string
			for _, m := range ser.Items {
				members = append(members, m.Item.Title+" #"+m.Label)
			}
			out[ser.Series.Title] = strings.Join(members, ", ")
		}
		return out
	}

	added(owner, "Dune", "", "", "")
	blood := added(owner, "Blood of Elves", "The Witcher", "OL1L", "1")
	if got := shelf(owner); len(got) != 0 {
		t.Fatalf("one book of a series made a series: %v", got)
	}
	added(owner, "Baptism of Fire", "The Witcher", "OL1L", "3")
	added(owner, "The Last Wish", "The Witcher", "OL1L", "0.5")
	added(owner, "Time of Contempt", "The Witcher", "OL1L", "2")
	want := "The Last Wish #0.5, Blood of Elves #1, Time of Contempt #2, Baptism of Fire #3"
	if got := shelf(owner); len(got) != 1 || got["The Witcher"] != want {
		t.Fatalf("the series holds %v, want one Witcher series: %s", got, want)
	}

	var witcher uuid.UUID
	list, _ := s.ListSeries(owner, "book")
	witcher = list[0].Series.ID
	renamed := "Sapkowski"
	if _, err := s.UpdateEntity(owner, witcher, UpdateEntityInput{Title: &renamed}); err != nil {
		t.Fatal(err)
	}
	added(owner, "The Tower of the Swallow", "The Witcher", "OL1L", "4")
	if got := shelf(owner); len(got) != 1 || !strings.HasSuffix(got["Sapkowski"], "The Tower of the Swallow #4") {
		t.Fatalf("after the series was renamed the next book went to %v", got)
	}

	if _, err := s.ChangeSeries(owner, witcher, SeriesChange{Remove: []uuid.UUID{blood.ID}}); err != nil {
		t.Fatal(err)
	}
	added(owner, "Sword of Destiny", "The Witcher", "OL1L", "0.7")
	got := shelf(owner)["Sapkowski"]
	if strings.Contains(got, "Blood of Elves") || !strings.HasPrefix(got, "The Last Wish #0.5, Sword of Destiny #0.7, Time of Contempt #2") {
		t.Fatalf("a book taken out of the series came back, or the new one is out of order: %s", got)
	}

	locked := true
	if _, err := s.UpdateEntity(owner, witcher, UpdateEntityInput{Locked: &locked}); err != nil {
		t.Fatal(err)
	}
	added(ai, "Season of Storms", "The Witcher", "OL1L", "0.6")
	shelves := shelf(owner)
	if len(shelves) != 2 || strings.Contains(shelves["Sapkowski"], "Season of Storms") || !strings.Contains(shelves["The Witcher"], "Season of Storms #0.6") {
		t.Fatalf("an AI's book should make a series of its own, as if the locked one weren't there: %v", shelves)
	}
}
