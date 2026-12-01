package e2e

import (
	"strings"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/service"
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

	hits, err := svc.Search(ctx, "alfama", nil, 10)
	if err != nil || len(hits) != 3 {
		t.Fatalf("%d hits: %v", len(hits), err)
	}
	if hits[0].ID != titled.ID {
		t.Fatalf("the item titled Alfama ranks below %q", hits[0].Title)
	}
	for _, h := range hits {
		if h.ID == doc.ID && !strings.Contains(h.Snippet, "[Alfama]") {
			t.Fatalf("the document's hit has no quote from it: %q", h.Snippet)
		}
	}
}
