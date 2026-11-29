package e2e

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func feedWith(titles ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><rss version="2.0"><channel><title>Show</title>`)
	for i, title := range titles {
		fmt.Fprintf(&b, `<item><title>%s</title><guid>g-%s</guid><pubDate>%02d Nov 2026 06:00:00 +0000</pubDate></item>`, title, title, i+1)
	}
	b.WriteString(`</channel></rss>`)
	return b.String()
}

func TestPodcastRefreshAddsOnlyNewEpisodes(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	if err := svc.EnsureDevAccount(ctx, "owner", "arza-dev-password"); err != nil {
		t.Fatal(err)
	}
	uctx := userCtx("owner")

	feed := feedWith("one", "two")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(feed)) }))
	defer srv.Close()

	body := ""
	podcast := &domain.Entity{
		ID: domain.NewID(), Type: "podcast", Title: "Show", Body: &body,
		Properties: map[string]any{"status": "want"}, Metadata: map[string]any{"feed_url": srv.URL},
	}
	if err := svc.Store().Q().InsertEntity(ctx, podcast); err != nil {
		t.Fatal(err)
	}
	episodes := func() []domain.EntitySummary {
		t.Helper()
		list, err := svc.Store().Q().ListEntities(ctx, store.ListFilter{Types: []string{"episode"}, ParentID: &podcast.ID, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		return list
	}

	if added, err := svc.RefreshPodcast(uctx, podcast.ID); err != nil || added != 2 {
		t.Fatalf("first refresh: added=%d err=%v, want 2", added, err)
	}
	first := episodes()
	if _, err := svc.SetEpisodeDone(uctx, first[0].ID, true); err != nil {
		t.Fatal(err)
	}

	feed = feedWith("one", "two", "three")
	if added, _ := svc.RefreshPodcast(uctx, podcast.ID); added != 0 {
		t.Fatalf("a refresh right after another fetched the feed again and added %d", added)
	}
	if _, err := svc.Store().DB().ExecContext(ctx, `UPDATE entities SET metadata_fetched_at = '2026-01-01T00:00:00Z' WHERE id = ?`, podcast.ID.String()); err != nil {
		t.Fatal(err)
	}
	if added, err := svc.RefreshPodcast(uctx, podcast.ID); err != nil || added != 1 {
		t.Fatalf("later refresh: added=%d err=%v, want only the new episode", added, err)
	}

	all := episodes()
	if len(all) != 3 {
		t.Fatalf("podcast has %d episodes, want 3", len(all))
	}
	numbers := map[float64]string{}
	done := 0
	for _, ep := range all {
		n, _ := ep.Properties["number"].(float64)
		if other, dup := numbers[n]; dup {
			t.Fatalf("episodes %q and %q share number %v", other, ep.Title, n)
		}
		numbers[n] = ep.Title
		if d, _ := ep.Properties["done"].(bool); d {
			done++
		}
	}
	if numbers[3] != "three" {
		t.Fatalf("the new episode should be number 3, got %v", numbers)
	}
	if done != 1 {
		t.Fatalf("refresh changed what was already listened to: %d done, want 1", done)
	}
}
