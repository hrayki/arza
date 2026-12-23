package service

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func titlesIn(items []domain.EntitySummary) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Title)
	}
	return out
}

func TestADayHoldsWhatHappenedOnItWhereTheOwnerIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLibrary(t)
		defer l.db.Close()
		zone := "Asia/Tokyo"
		l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: &zone}))
		tokyo, err := time.LoadLocation(zone)
		l.ok(err)
		synctest.Sleep(time.Until(time.Date(2026, 5, 2, 0, 30, 0, 0, tokyo)))

		l.note("Written after midnight", "")
		book := l.item("book", "Dune", map[string]any{"status": "in_progress"})
		_, err = l.UpdateEntity(owner, book.ID, UpdateEntityInput{Properties: map[string]any{"status": "done"}})
		l.ok(err)
		due := l.item("task", "Due and done", map[string]any{"due_date": "2026-05-02"})
		loose := l.item("task", "Done without a date", nil)
		l.item("task", "Overdue", map[string]any{"due_date": "2026-05-01"})
		for _, task := range []*domain.Entity{due, loose} {
			_, err := l.CompleteTask(owner, task.ID, true, "")
			l.ok(err)
		}
		l.item("event", "Dinner", map[string]any{"start": "2026-05-02T10:00:00Z"})
		l.item("event", "Breakfast", map[string]any{"start": "2026-05-01T14:00:00Z"})

		day, err := l.GetDay(owner, "2026-05-02", "Europe/Berlin")
		l.ok(err)
		var planned []string
		for _, it := range day.Schedule {
			planned = append(planned, it.Item.Title)
		}
		slices.Sort(planned)
		if want := []string{"Dinner", "Due and done"}; !slices.Equal(planned, want) {
			t.Errorf("planned: %q, want %q", planned, want)
		}
		if got := titlesIn(day.Done); !slices.Equal(got, []string{"Done without a date"}) {
			t.Errorf("done: %q", got)
		}
		if got := titlesIn(day.Finished); !slices.Equal(got, []string{"Dune"}) {
			t.Errorf("finished: %q", got)
		}
		if len(day.Notes) != 1 || day.Notes[0].Note.Title != "Written after midnight" {
			t.Errorf("notes: %v", day.Notes)
		}
		before, err := l.GetDay(owner, "2026-05-01", "")
		l.ok(err)
		if len(before.Notes)+len(before.Done)+len(before.Finished) != 0 {
			t.Errorf("the day before holds %v", before)
		}
	})
}

func TestAFinishedDayFollowsTheStatus(t *testing.T) {
	l := newLibrary(t)
	book := l.item("book", "Dune", map[string]any{"status": "want"})
	set := func(props map[string]any) {
		t.Helper()
		_, err := l.UpdateEntity(owner, book.ID, UpdateEntityInput{Properties: props})
		l.ok(err)
	}
	finished := func() any { return l.get(book.ID).Properties["finished_on"] }

	set(map[string]any{"status": "done", "finished_on": "2020-02-03"})
	set(map[string]any{"current_page": 10})
	if finished() != "2020-02-03" {
		t.Fatalf("a chosen day became %v", finished())
	}
	set(map[string]any{"status": "in_progress"})
	if finished() != nil {
		t.Fatalf("a book being read again was finished on %v", finished())
	}
	l.ok(l.UndoActivity(owner, l.last(book.ID).ID))
	if finished() != "2020-02-03" {
		t.Fatalf("undoing it left %v", finished())
	}
	set(map[string]any{"finished_on": "2019-05-06"})
	chosen := l.last(book.ID).ID
	set(map[string]any{"status": "want"})
	l.ok(l.UndoActivity(owner, chosen))
	if finished() != nil {
		t.Fatalf("a book still to be read was finished on %v", finished())
	}
	set(map[string]any{"status": "done"})
	if finished() != time.Now().UTC().Format(time.DateOnly) {
		t.Fatalf("finishing it today says %v", finished())
	}
}

func TestTasksAreOverduePlannedOrSomeday(t *testing.T) {
	l := newLibrary(t)
	today := time.Now().UTC()
	day := func(ahead int) string { return today.AddDate(0, 0, ahead).Format(time.DateOnly) }
	l.item("task", "last week", map[string]any{"due_date": day(-7)})
	l.item("task", "yesterday", map[string]any{"due_date": day(-1)})
	l.item("task", "tomorrow", map[string]any{"due_date": day(1)})
	l.item("task", "today", map[string]any{"due_date": day(0)})
	l.item("task", "someday", nil)
	for when, want := range map[domain.TaskWhen][]string{
		domain.TaskOverdue: {"yesterday", "last week"}, domain.TaskPlanned: {"today", "tomorrow"}, domain.TaskSomeday: {"someday"},
	} {
		page, err := l.ListTasks(owner, TasksQuery{When: when})
		l.ok(err)
		if got := titlesIn(page.Tasks); !slices.Equal(got, want) || page.Total != len(want) {
			t.Errorf("%s: %q of %d, want %q", when, got, page.Total, want)
		}
	}
}
