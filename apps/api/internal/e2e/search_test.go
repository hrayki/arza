package e2e

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func TestSearchRanksTitlesFirstAndQuotesDocuments(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := userCtx("owner")
	body := "We walked up through Alfama to the castle, then back down to Alfama for dinner in Alfama."
	if _, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Lisbon days", Body: &body}); err != nil {
		t.Fatal(err)
	}
	titled, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Alfama"})
	if err != nil {
		t.Fatal(err)
	}
	text := "Hotel booking. Check-in at the Pateo do Alfama guesthouse after three."
	doc, _, err := svc.UploadFile(ctx, "booking.txt", "text/plain", strings.NewReader(text), int64(len(text)), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ReadFileText(ctx, doc.ID, 0, 0); err != nil {
		t.Fatal(err)
	}

	hits, err := svc.Search(ctx, "alfama", nil, "", 10)
	if err != nil || len(hits) != 3 {
		t.Fatalf("%d hits: %v", len(hits), err)
	}
	if hits[0].ID != titled.ID {
		t.Fatalf("the item titled Alfama ranks below %q", hits[0].Title)
	}
	for _, h := range hits {
		if h.ID == doc.ID && !strings.Contains(h.Snippet, "⟦Alfama⟧") {
			t.Fatalf("the document's hit has no quote from it: %q", h.Snippet)
		}
	}
}

func TestAnAIClientReadsMatchesInBrackets(t *testing.T) {
	o, cookies := newOwnerServer(t)
	session := o.mcp(o.token(cookies, "write"))
	if answer, failed := callTool(t, session, "create_item", map[string]any{"type": "note", "title": "Lisbon days", "body": "Down to Alfama for dinner."}); failed {
		t.Fatal(answer)
	}
	for _, detail := range []bool{false, true} {
		answer, failed := callTool(t, session, "search", map[string]any{"query": "alfama", "detail": detail})
		if failed || !strings.Contains(answer, "[Alfama]") || strings.ContainsAny(answer, "⟦⟧") {
			t.Errorf("with detail %v the search answers %s", detail, answer)
		}
	}
}

func TestSearchFindsPeopleSeriesAndTypos(t *testing.T) {
	svc, _ := newTestService(t)
	ctx, actx := userCtx("owner"), aiCtx("Claude")
	insert := func(typ domain.Type, title string, md map[string]any, locked bool) *domain.Entity {
		t.Helper()
		body := ""
		e := &domain.Entity{Type: typ, Title: title, Body: &body, Metadata: md, Locked: locked}
		insert(t, svc, e)
		return e
	}
	mort := insert("book", "Mort", map[string]any{"authors": []any{"Terry Pratchett"}, "year": 1987.0}, false)
	hades := insert("game", "Hades", map[string]any{"developers": []any{"Supergiant Games"}, "authors": []any{"Supergiant Games"}}, false)
	secret := insert("book", "Guards! Guards!", map[string]any{"authors": []any{"Terry Pratchett"}}, true)
	review := "Pratchett at his best."
	note, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Reading log", Body: &review})
	if err != nil {
		t.Fatal(err)
	}
	titled, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "note", Title: "Pratchett"})
	if err != nil {
		t.Fatal(err)
	}

	ids := func(ctx context.Context, query string) []uuid.UUID {
		t.Helper()
		hits, err := svc.Search(ctx, query, nil, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		var out []uuid.UUID
		for _, h := range hits {
			out = append(out, h.ID)
		}
		return out
	}
	got := ids(ctx, "pratchett")
	want := []uuid.UUID{titled.ID, mort.ID, secret.ID, note.ID}
	if len(got) != 4 || got[0] != want[0] || got[3] != want[3] {
		t.Fatalf("want the title, then the books by him, then the note: %v", got)
	}
	if got := ids(actx, "pratchett"); slices.Contains(got, secret.ID) {
		t.Fatal("a locked book reached an AI through its author")
	}
	if got := ids(ctx, "supergiant"); len(got) != 1 || got[0] != hades.ID {
		t.Fatalf("a game isn't found by its developer: %v", got)
	}
	for _, typo := range []string{"Prachett", "Pratchet", "Supergaint", "Hdaes"} {
		if got := ids(actx, typo); len(got) == 0 {
			t.Fatalf("%q finds nothing", typo)
		}
	}
	if got := ids(actx, "Guadrs"); len(got) != 0 {
		t.Fatalf("a typo found a locked book for an AI: %v", got)
	}

	ser, err := svc.CreateEntity(ctx, service.CreateEntityInput{Type: "series", Title: "Discworld", Properties: map[string]any{"kind": "book"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeSeries(ctx, ser.ID, service.SeriesChange{Add: []service.SeriesEntry{{ID: mort.ID}}}); err != nil {
		t.Fatal(err)
	}
	if got := ids(ctx, "discworld"); len(got) != 2 || got[0] != ser.ID || got[1] != mort.ID {
		t.Fatalf("want the series, then its book: %v", got)
	}
	renamed := "Disc World"
	if _, err := svc.UpdateEntity(ctx, ser.ID, service.UpdateEntityInput{Title: &renamed}); err != nil {
		t.Fatal(err)
	}
	if got := ids(ctx, "discworld"); len(got) != 0 {
		t.Fatalf("the old series name still finds: %v", got)
	}

	asServer(t, svc, func(tx *store.Admin) error {
		return tx.ChangeMetadata(context.Background(), mort.ID, func(md map[string]any) error {
			md["authors"] = []any{"Neil Gaiman"}
			return nil
		})
	})
	if got := ids(ctx, "gaiman"); len(got) != 1 || got[0] != mort.ID {
		t.Fatalf("new metadata isn't searchable: %v", got)
	}
}
