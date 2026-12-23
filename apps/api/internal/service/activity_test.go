package service

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

var assistant = domain.WithPrincipal(context.Background(), domain.Principal{
	Username: "owner", Actor: domain.Actor{Kind: domain.ActorClient, ID: "assistant", Label: "Assistant"}, CanWrite: true,
})

func (l *testLibrary) write(ctx context.Context, id uuid.UUID, title, body string) {
	l.t.Helper()
	_, err := l.UpdateEntity(ctx, id, UpdateEntityInput{Title: &title, Body: &body})
	l.ok(err)
}

func (l *testLibrary) note(title, body string) *domain.Entity {
	l.t.Helper()
	e, err := l.CreateEntity(owner, CreateEntityInput{Type: domain.TypeNote, Title: title, Body: &body})
	l.ok(err)
	return e
}

func (l *testLibrary) history(id uuid.UUID) []domain.Activity {
	l.t.Helper()
	list, err := l.ListActivity(owner, domain.ActivityFilter{EntityID: &id}, 200, 0)
	l.ok(err)
	return list
}

func (l *testLibrary) words(id uuid.UUID) string {
	l.t.Helper()
	e := l.get(id)
	return e.Title + ": " + *e.Body
}

func TestAnHourOfTypingIsOneChangeToUndo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLibrary(t)
		defer l.db.Close()
		note := l.note("Plan", "as it was")
		synctest.Sleep(time.Minute)
		for i := range 400 {
			synctest.Sleep(9 * time.Second)
			l.write(owner, note.ID, fmt.Sprintf("Plan %d", i), fmt.Sprintf("word %d", i))
		}
		history := l.history(note.ID)
		if len(history) != 2 || history[0].Changes["title"] != "Plan 399" || !history[0].CreatedAt.Equal(time.Now()) {
			t.Fatalf("an hour of typing left %d entries, the latest %v at %s", len(history), history[0].Changes["title"], history[0].CreatedAt)
		}
		l.ok(l.UndoActivity(owner, history[0].ID))
		if got := l.words(note.ID); got != "Plan: as it was" {
			t.Fatalf("undoing the typing left %q", got)
		}
	})
}

func TestTypingStartsANewChangeAfterAnythingElse(t *testing.T) {
	folder := func(l *testLibrary) uuid.UUID { return l.item("folder", "Trips", nil).ID }
	update := func(l *testLibrary, ctx context.Context, id uuid.UUID, in UpdateEntityInput) {
		l.t.Helper()
		_, err := l.UpdateEntity(ctx, id, in)
		l.ok(err)
	}
	for name, c := range map[string]struct {
		before, between func(l *testLibrary, note uuid.UUID)
	}{
		"ten minutes": {between: func(*testLibrary, uuid.UUID) { synctest.Sleep(10*time.Minute + time.Second) }},
		"a property": {between: func(l *testLibrary, id uuid.UUID) {
			update(l, owner, id, UpdateEntityInput{Properties: map[string]any{"pinned": true}})
		}},
		"a move": {between: func(l *testLibrary, id uuid.UUID) {
			to := folder(l)
			update(l, owner, id, UpdateEntityInput{MoveTo: &to})
		}},
		"a lock": {between: func(l *testLibrary, id uuid.UUID) { update(l, owner, id, UpdateEntityInput{Locked: new(true)}) }},
		"a link's new label": {
			before: func(l *testLibrary, id uuid.UUID) { l.ok(l.LinkEntities(owner, id, folder(l), "")) },
			between: func(l *testLibrary, id uuid.UUID) {
				links, err := l.ListRelations(owner, id)
				l.ok(err)
				l.ok(l.LinkEntities(owner, id, links[0].TargetID, "see also"))
			},
		},
		"a delete and a restore": {between: func(l *testLibrary, id uuid.UUID) {
			l.trash(id)
			_, err := l.RestoreEntity(owner, id)
			l.ok(err)
		}},
		"an AI client": {between: func(l *testLibrary, id uuid.UUID) { l.write(assistant, id, "Plan", "rewritten") }},
		"the undo of a change from before": {
			before: func(l *testLibrary, id uuid.UUID) {
				update(l, owner, id, UpdateEntityInput{Properties: map[string]any{"pinned": true}})
			},
			between: func(l *testLibrary, id uuid.UUID) { l.ok(l.UndoActivity(owner, l.history(id)[1].ID)) },
		},
		"an undo that found nothing left to do": {
			before: func(l *testLibrary, id uuid.UUID) {
				target := folder(l)
				l.ok(l.LinkEntities(owner, id, target, ""))
				_, err := l.UnlinkEntities(owner, id, target)
				l.ok(err)
			},
			between: func(l *testLibrary, id uuid.UUID) { l.ok(l.UndoActivity(owner, l.history(id)[2].ID)) },
		},
		"a locked folder around it": {
			before: func(l *testLibrary, id uuid.UUID) {
				to := folder(l)
				update(l, owner, id, UpdateEntityInput{MoveTo: &to})
			},
			between: func(l *testLibrary, id uuid.UUID) {
				update(l, owner, *l.get(id).ParentID, UpdateEntityInput{Locked: new(true)})
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newLibrary(t)
				defer l.db.Close()
				note := l.note("Plan", "")
				if c.before != nil {
					synctest.Sleep(time.Second)
					c.before(l, note.ID)
				}
				synctest.Sleep(time.Second)
				l.write(owner, note.ID, "Plan", "one")
				synctest.Sleep(time.Second)
				c.between(l, note.ID)
				synctest.Sleep(time.Second)
				was := l.words(note.ID)
				l.write(owner, note.ID, "Plan", "two")
				l.ok(l.UndoActivity(owner, l.history(note.ID)[0].ID))
				if got := l.words(note.ID); got != was {
					t.Fatalf("undoing the last typing left %q, want %q", got, was)
				}
			})
		})
	}
}

func TestTypingAfterAnUndoIsItsOwnChange(t *testing.T) {
	l := newLibrary(t)
	note := l.note("Plan", "as it was")
	l.write(owner, note.ID, "Plan", "a mistake")
	l.ok(l.UndoActivity(owner, l.last(note.ID).ID))
	l.write(owner, note.ID, "Plan", "better")
	l.ok(l.UndoActivity(owner, l.last(note.ID).ID))
	if got := l.words(note.ID); got != "Plan: as it was" {
		t.Fatalf("undoing what was typed after an undo left %q", got)
	}
}

func TestWhatIsTypedInALockedFolderStaysHiddenFromAI(t *testing.T) {
	l := newLibrary(t)
	folder := l.item("folder", "Diary", nil)
	note := l.note("Day", "")
	_, err := l.UpdateEntity(owner, note.ID, UpdateEntityInput{MoveTo: &folder.ID})
	l.ok(err)
	l.write(owner, note.ID, "Day", "in the open")
	_, err = l.UpdateEntity(owner, folder.ID, UpdateEntityInput{Locked: new(true)})
	l.ok(err)
	l.write(owner, note.ID, "A secret", "behind the lock")
	_, err = l.UpdateEntity(owner, folder.ID, UpdateEntityInput{Locked: new(false)})
	l.ok(err)
	seen, err := l.ListActivity(assistant, domain.ActivityFilter{EntityID: &note.ID}, 200, 0)
	l.ok(err)
	for _, a := range seen {
		if a.Changes["title"] == "A secret" {
			t.Fatalf("an AI client reads a title typed behind a lock: %v", a.Changes)
		}
	}
}

func TestUndoingAnOlderChangeKeepsWhatWasTypedSince(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLibrary(t)
		defer l.db.Close()
		note := l.note("Plan", "")
		synctest.Sleep(time.Second)
		l.write(assistant, note.ID, "Plan by AI", "")
		renamed := l.last(note.ID)
		for _, typed := range []string{"my", "my words"} {
			synctest.Sleep(time.Second)
			l.write(owner, note.ID, "Plan by AI", typed)
		}
		l.ok(l.UndoActivity(owner, renamed.ID))
		if got := l.words(note.ID); got != "Plan: my words" {
			t.Fatalf("undoing the AI's title left %q", got)
		}
		synctest.Sleep(time.Second)
		l.write(assistant, note.ID, "Plan", "my words, tidied")
		synctest.Sleep(time.Second)
		l.write(assistant, note.ID, "Plan", "my words, tidied again")
		l.ok(l.UndoActivity(owner, l.last(note.ID).ID))
		if got := l.words(note.ID); got != "Plan: my words, tidied" {
			t.Fatalf("an AI client's changes were put together: undoing the last left %q", got)
		}
	})
}
