package service

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func TestActivitySaysWhatEachEditChanged(t *testing.T) {
	l := newLibrary(t)
	folder := l.item("folder", "House", nil)
	book := l.item("book", "Dune", map[string]any{"status": "in_progress", "current_page": 157})
	note := l.note("Shelf", "one two")
	edit := func(e *domain.Entity, in UpdateEntityInput) {
		t.Helper()
		_, err := l.UpdateEntity(owner, e.ID, in)
		l.ok(err)
	}
	edit(book, UpdateEntityInput{Properties: map[string]any{"current_page": 171}})
	edit(book, UpdateEntityInput{Properties: map[string]any{"status": "done", "current_page": nil}})
	body := "one two three"
	edit(note, UpdateEntityInput{Body: &body})
	edit(note, UpdateEntityInput{MoveTo: &folder.ID})
	l.trash(folder.ID)

	said := func(e *domain.Entity) (out []string) {
		for _, act := range l.history(e.ID) {
			if act.Action != domain.ActionUpdated {
				continue
			}
			for _, c := range act.Changed {
				out = append(out, fmt.Sprintf("%s: %s → %s", c.What, c.From, c.To))
			}
		}
		return out
	}
	if got, want := said(book), []string{"status: in_progress → done", "current_page: 171 → ", "current_page: 157 → 171"}; !slices.Equal(got, want) {
		t.Errorf("the book's edits say %q, want %q", got, want)
	}
	if got, want := said(note), []string{"words: 2 → 3"}; !slices.Contains(got, want[0]) {
		t.Errorf("the note's edits say %q, want %q among them", got, want)
	}
}
