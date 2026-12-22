package service

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (l *testLibrary) put(e domain.Entity) uuid.UUID {
	l.t.Helper()
	e.ID = domain.NewID()
	l.ok(l.library.Server(context.Background(), func(tx *store.Admin) error { return tx.InsertEntity(context.Background(), &e) }))
	return e.ID
}

func (l *testLibrary) file(title string, kind domain.FileKind, folder *uuid.UUID) uuid.UUID {
	l.t.Helper()
	return l.put(domain.Entity{Type: domain.TypeFile, Title: title, ParentID: folder, Metadata: domain.Fields(domain.FileMetadata{Kind: kind})})
}

func everyPage[T any](t *testing.T, want []T, read func(limit, offset int) ([]T, int)) {
	t.Helper()
	var got []T
	for offset := 0; offset < len(want)+2; offset += 2 {
		page, total := read(2, offset)
		if total != len(want) {
			t.Fatalf("at %d the total is %d, want %d", offset, total, len(want))
		}
		got = append(got, page...)
	}
	if len(got) != len(want) {
		t.Fatalf("the pages hold %d rows, want %d", len(got), len(want))
	}
}

func TestTasksComeInTheOrderToDoThem(t *testing.T) {
	l := newLibrary(t)
	task := func(title string, props map[string]any) {
		t.Helper()
		_, err := l.CreateEntity(owner, CreateEntityInput{Type: domain.TypeTask, Title: title, Properties: props})
		l.ok(err)
	}
	task("someday, changed first", nil)
	task("later day", map[string]any{"due_date": "2026-05-02", "due_time": "08:00", "priority": "high"})
	task("no time, high", map[string]any{"due_date": "2026-05-01", "priority": "high"})
	task("late in the day", map[string]any{"due_date": "2026-05-01", "due_time": "18:00", "priority": "high"})
	task("early, plain", map[string]any{"due_date": "2026-05-01", "due_time": "09:00"})
	task("early, low", map[string]any{"due_date": "2026-05-01", "due_time": "09:00", "priority": "low"})
	task("early, medium", map[string]any{"due_date": "2026-05-01", "due_time": "09:00", "priority": "medium"})
	task("early, high", map[string]any{"due_date": "2026-05-01", "due_time": "09:00", "priority": "high"})
	task("someday, high", map[string]any{"priority": "high"})
	task("someday, changed last", map[string]any{"done": false})
	task("done long ago", map[string]any{"done": true, "completed_at": "2026-01-01T10:00:00Z", "due_date": "2026-09-01"})
	task("done today", map[string]any{"done": true, "completed_at": "2026-04-01T10:00:00Z"})
	task("done between", map[string]any{"done": true, "completed_at": "2026-04-01T11:00:00+02:00"})

	read := func(done bool, limit, offset int) (titles []string, total int) {
		t.Helper()
		page, err := l.ListTasks(owner, done, limit, offset)
		l.ok(err)
		for _, task := range page.Tasks {
			titles = append(titles, task.Title)
		}
		return titles, page.Total
	}
	for done, want := range map[bool][]string{
		false: {"early, high", "early, medium", "early, low", "early, plain", "late in the day", "no time, high", "later day",
			"someday, high", "someday, changed last", "someday, changed first"},
		true: {"done today", "done between", "done long ago"},
	} {
		if got, _ := read(done, 0, 0); !slices.Equal(got, want) {
			t.Errorf("done %v: %q, want %q", done, got, want)
		}
		everyPage(t, want, func(limit, offset int) ([]string, int) { return read(done, limit, offset) })
	}
}

func TestFilesComeNewestFirstAPageAtATime(t *testing.T) {
	l := newLibrary(t)
	folder := l.put(domain.Entity{Type: domain.TypeFileFolder, Title: "Papers"})
	inside := l.put(domain.Entity{Type: domain.TypeFileFolder, Title: "Older", ParentID: &folder})
	first := l.file("first.pdf", domain.FilePDF, nil)
	second := l.file("second.txt", domain.FileText, &folder)
	third := l.file("third.pdf", domain.FilePDF, &inside)
	fourth := l.file("fourth.pdf", domain.FilePDF, &folder)
	fifth := l.file("fifth.txt", domain.FileText, nil)
	l.ok(l.DeleteEntity(owner, l.file("gone.pdf", domain.FilePDF, nil)))

	read := func(q FilesQuery) (ids []uuid.UUID, total int) {
		t.Helper()
		page, err := l.ListFiles(owner, q)
		l.ok(err)
		for _, file := range page.Files {
			ids = append(ids, file.ID)
		}
		return ids, page.Total
	}
	for _, c := range []struct {
		asked string
		query FilesQuery
		want  []uuid.UUID
	}{
		{"all", FilesQuery{}, []uuid.UUID{fifth, fourth, third, second, first}},
		{"in a folder", FilesQuery{FolderID: &folder}, []uuid.UUID{fourth, second}},
		{"in no folder", FilesQuery{Top: true}, []uuid.UUID{fifth, first}},
		{"PDFs", FilesQuery{Kind: domain.FilePDF}, []uuid.UUID{fourth, third, first}},
	} {
		if got, total := read(c.query); !slices.Equal(got, c.want) || total != len(c.want) {
			t.Errorf("%s: %v of %d, want %v", c.asked, got, total, c.want)
		}
		everyPage(t, c.want, func(limit, offset int) ([]uuid.UUID, int) {
			c.query.Limit, c.query.Offset = limit, offset
			return read(c.query)
		})
	}
}

func TestSearchPicksAKindOfFileBeforeItCutsTheList(t *testing.T) {
	l := newLibrary(t)
	for range 3 {
		l.file("harbor", domain.FilePDF, nil)
	}
	wanted := l.file("the harbor log of many long years", domain.FileText, nil)
	for stage, query := range map[string]string{"whole words": "harbor", "part of a word": "arbo", "a typo": "habror"} {
		hits, err := l.Search(owner, query, nil, domain.FileText, 1)
		l.ok(err)
		if len(hits) != 1 || hits[0].ID != wanted {
			t.Errorf("%s: %q finds %+v", stage, query, hits)
		}
	}
}
