package service

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (l *testLibrary) episodes() string {
	l.t.Helper()
	return l.one(`SELECT group_concat(title, ' ') FROM (SELECT title FROM entities WHERE type = 'episode' AND deleted_at IS NULL ORDER BY json_extract(properties, '$.number'))`)
}

func TestARefreshNeverBringsBackEpisodesThatWereDeleted(t *testing.T) {
	l := newLibrary(t)
	details := &domain.ShowMetadata{AirStatus: "Running"}
	show := &catalog.Title{ID: "1", Title: "Severance", Details: details, Episodes: []catalog.Episode{
		{ID: "11", Season: 1, Number: 1, Title: "One"}, {ID: "12", Season: 1, Number: 2, Title: "Two"},
	}}
	l.catalogs = []catalog.Provider{&shelf{kind: catalog.KindShow, title: func() *catalog.Title { return show }}}
	e, _, err := l.AddCatalogTitle(owner, catalog.KindShow, "1", "in_progress")
	l.ok(err)
	two := l.one(`SELECT id FROM entities WHERE title = 'Two'`)
	l.sql(`UPDATE entities SET deleted_at = '2026-01-01T00:00:00.000000000Z' WHERE id = ?`, two)
	refresh := func() int {
		t.Helper()
		res, err := l.RefreshTitle(owner, e.ID, true)
		l.ok(err)
		return res.Added
	}
	if added := refresh(); added != 0 || l.episodes() != "One" {
		t.Fatalf("with episode two in the trash a refresh added %d: %s", added, l.episodes())
	}
	l.ok(l.RunMaintenance(context.Background(), time.Now()))
	if left := l.one(`SELECT count(*) FROM entities WHERE id = ?`, two); left != "0" {
		t.Fatal("the trash wasn't emptied")
	}
	show.Episodes = append(show.Episodes, catalog.Episode{ID: "13", Season: 1, Number: 3, Title: "Three"})
	details.AirStatus = "Ended"
	if added := refresh(); added != 1 || l.episodes() != "One Three" {
		t.Fatalf("once episode two left the trash a refresh added %d: %s", added, l.episodes())
	}
	if status := l.get(e.ID).Metadata["air_status"]; status != "Ended" {
		t.Fatalf("the show is %v", status)
	}
}

func TestARefreshThatFindsNothingNewIsNotAChange(t *testing.T) {
	l := newLibrary(t)
	show := &catalog.Title{ID: "1", Title: "Severance", Details: &domain.ShowMetadata{}, Episodes: []catalog.Episode{{ID: "11", Season: 1, Number: 1, Title: "One"}}}
	l.catalogs = []catalog.Provider{&shelf{kind: catalog.KindShow, title: func() *catalog.Title { return show }}}
	e, _, err := l.AddCatalogTitle(owner, catalog.KindShow, "1", "")
	l.ok(err)
	if _, err := l.RefreshTitle(owner, e.ID, true); err != nil {
		t.Fatal(err)
	}
	if now := l.get(e.ID); !now.UpdatedAt.Equal(e.UpdatedAt) || !now.MetadataFetchedAt.After(*e.MetadataFetchedAt) {
		t.Fatalf("updated %v, was %v; fetched %v", now.UpdatedAt, e.UpdatedAt, now.MetadataFetchedAt)
	}
}

func TestATitleAddedTwiceAtOnceIsAddedOnce(t *testing.T) {
	l := newLibrary(t)
	var fetching sync.WaitGroup
	fetching.Add(2)
	l.catalogs = []catalog.Provider{&shelf{kind: catalog.KindMovie, title: func() *catalog.Title {
		fetching.Done()
		fetching.Wait()
		return &catalog.Title{ID: "603", Title: "The Matrix", Details: &domain.MovieMetadata{}}
	}}}
	var adding sync.WaitGroup
	outcomes := make([]string, 2)
	for i := range outcomes {
		adding.Go(func() {
			_, outcome, err := l.AddCatalogTitle(owner, catalog.KindMovie, "603", "")
			if err != nil {
				t.Error(err)
			}
			outcomes[i] = outcome
		})
	}
	adding.Wait()
	if n := l.one(`SELECT count(*) FROM entities WHERE type = 'movie'`); n != "1" || outcomes[0] == outcomes[1] {
		t.Fatalf("%s copies of the movie; the answers: %v", n, outcomes)
	}
}

func TestUndoingANewEditionBringsBackTheOldOnesDetails(t *testing.T) {
	l := newLibrary(t)
	l.catalogs = []catalog.Provider{&shelf{kind: catalog.KindBook,
		title: func() *catalog.Title {
			return &catalog.Title{ID: "OL1W", Title: "Mort", Details: &domain.BookMetadata{Pages: 272, ISBN: "0575041714"}}
		},
		edition: &catalog.Edition{ID: "OL2M", Title: "Gevatter Tod", Pages: 320, Publisher: "Heyne", Published: "June 1990"},
	}}
	book, _, err := l.AddCatalogTitle(owner, catalog.KindBook, "OL1W", "")
	l.ok(err)
	changed, err := l.SetBookEdition(owner, book.ID, "OL2M")
	l.ok(err)
	if changed.Title != "Gevatter Tod" || changed.Metadata["pages"] != 320.0 || changed.Metadata["year"] != 1990.0 || changed.Metadata["isbn"] != "0575041714" {
		t.Fatalf("the new edition: %s %v", changed.Title, changed.Metadata)
	}
	l.ok(l.UndoActivity(owner, l.last(book.ID).ID))
	back := l.get(book.ID)
	if back.Title != "Mort" || back.Metadata["pages"] != 272.0 || back.Metadata["publisher"] != nil || back.Metadata["year"] != book.Metadata["year"] || back.Properties["edition_id"] != nil {
		t.Fatalf("undone: %s %v %v", back.Title, back.Metadata, back.Properties)
	}
	l.ok(l.UndoActivity(owner, l.last(book.ID).ID))
	if again := l.get(book.ID); again.Title != "Gevatter Tod" || again.Metadata["publisher"] != "Heyne" {
		t.Fatalf("the undo undone: %s %v", again.Title, again.Metadata)
	}
}

func TestUndoIsRecordedAndCanBeUndone(t *testing.T) {
	l := newLibrary(t)
	write := func(e *domain.Entity, body string) {
		t.Helper()
		_, err := l.UpdateEntity(owner, e.ID, UpdateEntityInput{Body: &body})
		l.ok(err)
	}
	note := l.item("note", "Plan", nil)
	write(note, "first")
	edit := l.last(note.ID)
	write(note, "an hour of work")
	l.ok(l.UndoActivity(owner, edit.ID))
	if body := *l.get(note.ID).Body; body != "" {
		t.Fatalf("undone: %q", body)
	}
	l.ok(l.UndoActivity(owner, l.last(note.ID).ID))
	if body := *l.get(note.ID).Body; body != "an hour of work" {
		t.Fatalf("what was written after the undone edit is gone: %q", body)
	}
	if err := l.UndoActivity(owner, edit.ID); domain.ReasonOf(err) != domain.BadInput {
		t.Fatalf("undoing the same change twice: %v", err)
	}

	folder := l.item("folder", "Trips", nil)
	made := l.last(folder.ID)
	inside, err := l.CreateEntity(owner, CreateEntityInput{Type: "note", Title: "Packing", ParentID: &folder.ID})
	l.ok(err)
	l.ok(l.UndoActivity(owner, made.ID))
	l.ok(l.UndoActivity(owner, l.last(folder.ID).ID))
	if back := l.get(inside.ID); back.ParentID == nil || *back.ParentID != folder.ID {
		t.Fatalf("the folder came back without what was in it: %+v", back)
	}

	l.ok(l.UpdateSettings(owner, SettingsChange{Theme: new(ThemeDark)}))
	setting := l.one(`SELECT id FROM activity WHERE entity_id IS NULL ORDER BY created_at DESC LIMIT 1`)
	l.ok(l.UndoActivity(owner, mustID(t, setting)))
	if n := l.one(`SELECT count(*) FROM activity WHERE entity_id IS NULL`); n != "2" {
		t.Fatalf("%s changes of settings on record, want the change and its undo", n)
	}
}

func TestUpNextFollowsTheOwnersDay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLibrary(t)
		defer l.db.Close()
		l.catalogs = []catalog.Provider{&shelf{kind: catalog.KindShow, title: func() *catalog.Title {
			return &catalog.Title{ID: "1", Title: "Severance", Details: &domain.ShowMetadata{}, Episodes: []catalog.Episode{
				{ID: "11", Season: 1, Number: 1, Title: "Tomorrow", Aired: "2000-01-01"}, {ID: "12", Season: 1, Number: 2, Title: "Out", Aired: "1999-12-20"},
			}}
		}}}
		_, _, err := l.AddCatalogTitle(owner, catalog.KindShow, "1", "in_progress")
		l.ok(err)
		aired := map[string]int{"America/New_York": 1, "Europe/Lisbon": 2}
		for zone, want := range map[string]string{"America/New_York": "Out", "Europe/Lisbon": "Tomorrow"} {
			l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: new(zone)}))
			counts, err := l.CountShows(owner)
			l.ok(err)
			if len(counts) != 1 || counts[0].Aired != aired[zone] {
				t.Errorf("at %s in %s: %+v, want %d aired", time.Now().UTC(), zone, counts, aired[zone])
			}
			next, err := l.UpNext(owner)
			l.ok(err)
			if len(next) != 1 || next[0].NextEpisode.Title != want || next[0].Total != 2 {
				t.Errorf("at %s in %s: %+v, want %s", time.Now().UTC(), zone, next, want)
			}
		}
	})
}

func TestReminders(t *testing.T) {
	due := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		changed, now time.Time
		want         int
	}{
		"a minute late":                         {due.Add(-time.Hour), due.Add(time.Minute), 1},
		"not due yet":                           {due.Add(-time.Hour), due.Add(-time.Minute), 0},
		"the server was off for six hours":      {due.Add(-time.Hour), due.Add(6 * time.Hour), 1},
		"the server was off for two days":       {due.Add(-time.Hour), due.Add(48 * time.Hour), 0},
		"written down hours after it was due":   {due.Add(3 * time.Hour), due.Add(3*time.Hour + time.Minute), 0},
		"written down minutes after it was due": {due.Add(5 * time.Minute), due.Add(6 * time.Minute), 1},
	} {
		l := newLibrary(t)
		l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: new("Asia/Tokyo")}))
		task := l.item("task", "Call", map[string]any{"due_date": "2026-03-02", "due_time": "18:00"})
		l.sql(`UPDATE entities SET updated_at = ? WHERE id = ?`, domain.Timestamp(c.changed), task.ID.String())
		for range 3 {
			l.ok(l.remind(context.Background(), c.now))
		}
		list, err := l.ListNotifications(owner)
		l.ok(err)
		if len(list) != c.want {
			t.Errorf("%s: %d reminders, want %d", name, len(list), c.want)
		}
	}
}

func TestAReminderThatWasNotStoredIsTriedAgain(t *testing.T) {
	l := newLibrary(t)
	l.item("task", "Call", map[string]any{"due_date": "2026-03-02", "due_time": "18:00"})
	l.sql(`UPDATE entities SET updated_at = '2026-03-01T00:00:00.000000000Z'`)
	at := time.Date(2026, 3, 2, 18, 1, 0, 0, time.UTC)
	allow := l.refuse("notifications")
	if err := l.remind(context.Background(), at); err == nil {
		t.Fatal("the reminder was lost without a word")
	}
	allow()
	l.ok(l.remind(context.Background(), at.Add(time.Minute)))
	if n := l.one(`SELECT count(*) FROM notifications`); n != "1" {
		t.Fatalf("%s reminders", n)
	}
}

func TestTheScheduleFollowsTheOwnersZone(t *testing.T) {
	l := newLibrary(t)
	l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: new("Europe/Berlin")}))
	l.item("event", "Class", map[string]any{"start": "2026-10-19T07:00:00Z", "end": "2026-10-19T08:00:00Z", "repeat": "weekly"})
	l.item("event", "Late show", map[string]any{"start": "2026-10-31T23:30:00Z", "end": "2026-11-01T00:30:00Z"})
	list, err := l.ListSchedule(owner, "2026-10-26", "2026-11-01", "America/New_York")
	l.ok(err)
	var got []string
	for _, item := range list {
		got = append(got, fmt.Sprint(item.Date, " ", item.Start, " ", item.Item.Title))
	}
	want := "2026-10-26 2026-10-26T08:00:00Z Class, 2026-11-01 2026-10-31T23:30:00Z Late show"
	if s := strings.Join(got, ", "); s != want {
		t.Fatalf("the week is\n%s\nwant\n%s", s, want)
	}
}

func TestPhotosBelongToTheYearTheOwnerTookThem(t *testing.T) {
	l := newLibrary(t)
	l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: new("America/New_York")}))
	photo := l.read(l.upload("eve.png", picture(t, 40, 30)).ID)
	l.sql(`UPDATE entities SET metadata = json_set(metadata, '$.taken_at', '2020-01-01T03:00:00.000000000Z') WHERE id = ?`, photo.ID.String())
	page, err := l.ListPhotos(owner, PhotosQuery{Year: 2019})
	l.ok(err)
	if len(page.Photos) != 1 || page.Total != 1 || len(page.Years) != 1 || page.Years[0] != 2019 {
		t.Fatalf("a photo taken at 22:00 on New Year's Eve: %+v", page)
	}
	if days := thisDayInEarlierYears(time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)); days[0].From.Year() != 2020 {
		t.Fatalf("the last 29 February before 2024 was in %d", days[0].From.Year())
	}
}

func TestMaintenanceRepairsTheSearchIndex(t *testing.T) {
	l := newLibrary(t)
	l.item("note", "Zeppelin plans", nil)
	l.item("note", "Balloon plans", nil)
	l.sql(`DELETE FROM entities_fts WHERE title LIKE 'Zeppelin%'`)
	l.sql(`UPDATE entities SET title = 'Submarine plans' WHERE title = 'Balloon plans'`)
	l.sql(`INSERT INTO entities_fts (rowid, entity_id, title) VALUES (99999, 'gone', 'Airship')`)
	l.ok(l.RunMaintenance(context.Background(), time.Now()))
	for query, want := range map[string]int{"zeppelin": 1, "submarine": 1, "balloon": 0} {
		if hits, err := l.Search(owner, query, nil, "", 5); err != nil || len(hits) != want {
			t.Errorf("%q finds %d, want %d: %v", query, len(hits), want, err)
		}
	}
	if n := l.one(`SELECT count(*) FROM entities_fts WHERE rowid = 99999`); n != "0" {
		t.Error("the row of an item that is gone is still there")
	}
}

func TestARepeatingTaskKeepsItsDay(t *testing.T) {
	l := newLibrary(t)
	rent := l.item("task", "Pay rent", map[string]any{"due_date": "2027-01-31", "repeat": "monthly"})
	complete := func(due domain.Date, want string) {
		t.Helper()
		e, err := l.CompleteTask(owner, rent.ID, true, due)
		l.ok(err)
		if got := e.Properties["due_date"]; got != want || e.Properties["done"] == true {
			t.Fatalf("moved to %v, want %s", got, want)
		}
	}
	complete("", "2027-02-28")
	complete("", "2027-03-31")
	complete("2027-02-28", "2027-03-31")
	complete("2027-03-31", "2027-04-30")
	_, err := l.UpdateEntity(owner, rent.ID, UpdateEntityInput{Properties: map[string]any{"due_date": "2027-05-15"}})
	l.ok(err)
	complete("", "2027-06-15")
}

func TestUndoingAnEditKeepsWhatOtherEditsChanged(t *testing.T) {
	l := newLibrary(t)
	change := func(id uuid.UUID, in UpdateEntityInput) domain.Activity {
		t.Helper()
		_, err := l.UpdateEntity(owner, id, in)
		l.ok(err)
		return l.last(id)
	}
	title, body := "Plan 2027", "an hour of work"
	note := l.item("note", "Plan", nil)
	renamed := change(note.ID, UpdateEntityInput{Title: &title})
	change(note.ID, UpdateEntityInput{Body: &body})
	l.ok(l.UndoActivity(owner, renamed.ID))
	if e := l.get(note.ID); e.Title != "Plan" || *e.Body != body {
		t.Fatalf("undoing the new title left %q with %q", e.Title, *e.Body)
	}

	task := l.item("task", "Call Ana", nil)
	urgent := change(task.ID, UpdateEntityInput{Properties: map[string]any{"priority": "high"}})
	change(task.ID, UpdateEntityInput{Properties: map[string]any{"due_date": "2027-01-05"}})
	l.ok(l.UndoActivity(owner, urgent.ID))
	if e := l.get(task.ID); e.Properties["priority"] != nil || e.Properties["due_date"] != "2027-01-05" {
		t.Fatalf("undoing the priority left %v", e.Properties)
	}
}

func TestUndoingAnOldDeletionBringsBackNothingDeletedSince(t *testing.T) {
	l := newLibrary(t)
	folder := l.item("folder", "Trips", nil)
	note, err := l.CreateEntity(owner, CreateEntityInput{Type: "note", Title: "Packing", ParentID: &folder.ID})
	l.ok(err)
	inTrash := func(id uuid.UUID) bool {
		_, err := l.GetEntity(owner, id)
		return domain.ReasonOf(err) == domain.Missing
	}

	l.ok(l.DeleteEntity(owner, folder.ID))
	first := l.last(folder.ID)
	_, err = l.RestoreEntity(owner, note.ID)
	l.ok(err)
	l.ok(l.DeleteEntity(owner, note.ID))
	l.ok(l.UndoActivity(owner, first.ID))
	if inTrash(folder.ID) || !inTrash(note.ID) {
		t.Fatal("undoing the folder's deletion brought back a note deleted on its own afterwards")
	}

	l.ok(l.DeleteEntity(owner, folder.ID))
	second := l.last(folder.ID)
	_, err = l.RestoreEntity(owner, folder.ID)
	l.ok(err)
	l.ok(l.DeleteEntity(owner, folder.ID))
	if err := l.UndoActivity(owner, second.ID); domain.ReasonOf(err) != domain.BadInput || !inTrash(folder.ID) {
		t.Fatalf("undoing a deletion that was already reversed: %v", err)
	}
}
