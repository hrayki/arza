package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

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

func TestAnAIHearsNothingOfHiddenItems(t *testing.T) {
	l := newLibrary(t)
	ai := domain.WithPrincipal(context.Background(), domain.Principal{Actor: domain.Actor{Kind: domain.ActorClient, ID: "client", Label: "Client"}})
	photos, err := l.builtinRoot(owner, domain.BuiltinPhotos)
	l.ok(err)
	picture := l.put(domain.Entity{Type: domain.TypeFile, Title: "Hidden view", ParentID: &photos,
		Metadata: domain.Fields(domain.FileMetadata{Kind: domain.FileImage, Thumb: "a.jpg", TakenAt: "2026-05-02T10:00:00.000000000Z"})})
	artist := l.item("artist", "Hidden band", nil)
	other := l.item("artist", "Other hidden band", nil)
	song := l.put(domain.Entity{Type: domain.TypeTrack, Title: "Song", Properties: map[string]any{"artist": artist.ID.String(), "genre": "Rock"}})
	l.note("Open note", "![](arza:"+picture.String()+")\nSeen")
	for _, props := range []map[string]any{{"genre": "Folk"}, {"artist": other.ID.String()}, {"genre": "Jazz"}} {
		_, err := l.UpdateEntity(owner, song, UpdateEntityInput{Properties: props})
		l.ok(err)
	}
	hidden := []uuid.UUID{picture, artist.ID, other.ID,
		l.item("task", "Hidden task", map[string]any{"due_date": "2026-05-02"}).ID,
		l.item("event", "Hidden event", map[string]any{"start": "2026-05-02T10:00:00Z"}).ID,
		l.item("book", "Hidden book", map[string]any{"status": "done", "finished_on": "2026-05-02"}).ID,
		l.note("Hidden note", "Secret").ID,
	}
	for _, id := range hidden {
		_, err := l.UpdateEntity(owner, id, UpdateEntityInput{Locked: new(true)})
		l.ok(err)
	}

	list, err := l.ListActivity(ai, domain.ActivityFilter{EntityID: &song}, 10, 0)
	l.ok(err)
	var said []string
	for _, act := range list {
		for _, c := range act.Changed {
			said = append(said, fmt.Sprintf("%s: %s → %s", c.What, c.From, c.To))
		}
	}
	if want := []string{"genre: Folk → Jazz", "genre: Rock → Folk"}; !slices.Equal(said, want) {
		t.Errorf("an AI is told %q, want %q", said, want)
	}

	day, err := l.GetDay(ai, "2026-05-02", "")
	l.ok(err)
	notes, err := l.ListNotes(ai, nil, 10, 0)
	l.ok(err)
	activity, err := l.ListActivity(ai, domain.ActivityFilter{}, 100, 0)
	l.ok(err)
	for what, answer := range map[string]any{"the day": day, "the notes": notes, "the activity": activity} {
		raw, err := json.Marshal(answer)
		l.ok(err)
		if strings.Contains(strings.ToLower(string(raw)), "hidden") || strings.Contains(string(raw), artist.ID.String()) {
			t.Errorf("%s: %s", what, raw)
		}
	}
	if len(notes.Notes) != 1 || notes.Total != 1 || notes.Notes[0].Picture != nil {
		t.Errorf("the notes: %+v", notes)
	}
}
