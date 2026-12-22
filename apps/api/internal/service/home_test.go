package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (l *testLibrary) home() *Home {
	l.t.Helper()
	home, err := l.Home(owner, "")
	l.ok(err)
	return home
}

func (h *Home) says() string {
	var said []string
	for _, it := range h.Overdue {
		said = append(said, "late "+it.Title)
	}
	for _, it := range h.Schedule {
		when := "today"
		if it.Date != h.Date {
			when = string(it.Date)[5:]
		}
		said = append(said, when+" "+it.Item.Title)
	}
	for _, p := range h.OnThisDay {
		said = append(said, "then "+p.Title)
	}
	return string(h.Date) + ": " + strings.Join(said, ", ")
}

func TestHomeIsAboutTheOwnersDay(t *testing.T) {
	for zone, want := range map[string][]string{
		"Pacific/Auckland": {
			"2000-01-01: late Return books, today Water plants, today Night train, 01-02 Dentist, 01-08 Last of the week",
			"2000-01-02: late Water plants, late Return books, today Dentist, 01-08 Last of the week, 01-09 A week later",
		},
		"America/New_York": {
			"1999-12-31: today Return books, today Night train, 01-01 Water plants, 01-02 Dentist, then Fireworks",
			"2000-01-01: late Return books, 12-31 Night train, today Water plants, 01-02 Dentist, 01-08 Last of the week, then New year",
		},
	} {
		synctest.Test(t, func(t *testing.T) {
			l := newLibrary(t)
			defer l.db.Close()
			l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: &zone}))
			task := func(title, due string) uuid.UUID {
				return l.item("task", title, map[string]any{"due_date": due}).ID
			}
			task("Return books", "1999-12-31")
			task("Water plants", "2000-01-01")
			task("A week later", "2000-01-09")
			l.item("task", "Someday", nil)
			_, err := l.CompleteTask(owner, task("Already done", "1999-12-30"), true, "")
			l.ok(err)
			l.trash(task("Thrown away", "2000-01-01"))
			l.item("event", "Dentist", map[string]any{"all_day": true, "start_date": "2000-01-02"})
			l.item("event", "Last of the week", map[string]any{"all_day": true, "start_date": "2000-01-08"})
			l.item("event", "Night train", map[string]any{"start": "2000-01-01T04:00:00Z", "end": "2000-01-01T09:00:00Z"})
			photos, err := l.builtinRoot(owner, domain.BuiltinPhotos)
			l.ok(err)
			for title, taken := range map[string]string{"Fireworks": "1999-01-01T03:00:00.000000000Z", "New year": "1999-01-01T06:00:00.000000000Z"} {
				l.put(domain.Entity{Type: domain.TypeFile, Title: title, ParentID: &photos,
					Metadata: domain.Fields(domain.FileMetadata{Kind: domain.FileImage, TakenAt: domain.Moment(taken)})})
			}
			if zone == "America/New_York" {
				l.sql(`UPDATE entities SET metadata = json_set(metadata, '$.taken_at', '1998-12-31T18:00:00.000000000Z') WHERE title = 'Fireworks'`)
			} else {
				l.sql(`DELETE FROM entities WHERE title IN ('Fireworks', 'New year')`)
			}

			if got := l.home().says(); got != want[0] {
				t.Errorf("in %s\n%s\nwant\n%s", zone, got, want[0])
			}
			here, err := time.LoadLocation(zone)
			l.ok(err)
			now := time.Now().In(here)
			midnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, here)
			synctest.Sleep(time.Until(midnight) - time.Second)
			if got := l.home().Date; string(got) != want[0][:10] {
				t.Errorf("in %s, a second before midnight it is already %s", zone, got)
			}
			synctest.Sleep(time.Second)
			if got := l.home().says(); got != want[1] {
				t.Errorf("in %s, at midnight\n%s\nwant\n%s", zone, got, want[1])
			}
		})
	}
}

func TestTickingATaskLeavesItWhereItIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLibrary(t)
		defer l.db.Close()
		var tasks []uuid.UUID
		for _, title := range []string{"First", "Second", "Third"} {
			tasks = append(tasks, l.item("task", title, map[string]any{"due_date": "2000-01-01"}).ID)
			synctest.Sleep(time.Second)
		}
		_, err := l.CompleteTask(owner, tasks[1], true, "")
		l.ok(err)
		if got, want := l.home().says(), "2000-01-01: today First, today Second, today Third"; got != want {
			t.Errorf("%s\nwant\n%s", got, want)
		}
	})
}

func TestHomeHoldsWhatToGoOnWith(t *testing.T) {
	l := newLibrary(t)
	titles := func(items []domain.EntitySummary) (out []string) {
		for _, it := range items {
			out = append(out, it.Title)
		}
		return out
	}
	for title, status := range map[string]any{"Read": "done", "Archived": "dropped"} {
		l.item("article", title, map[string]any{"status": status})
	}
	l.item("article", "Begun long ago", map[string]any{"status": "in_progress"})
	for i := range homeToRead {
		l.item("article", fmt.Sprintf("Saved %d", i), nil)
	}
	l.file("scan.pdf", domain.FilePDF, nil)
	l.file("thrown away.pdf", domain.FilePDF, nil)
	l.trash(uuid.MustParse(l.one(`SELECT id FROM entities WHERE title = 'thrown away.pdf'`)))
	l.file("holiday.jpg", domain.FileImage, nil)
	l.file("holiday.mp4", domain.FileVideo, nil)
	l.file("song.flac", domain.FileAudio, nil)
	l.put(domain.Entity{Type: domain.TypeFile, Title: "not read yet"})

	home := l.home()
	if got, want := titles(home.ToRead), []string{"Begun long ago", "Saved 3", "Saved 2", "Saved 1"}; !slices.Equal(got, want) {
		t.Errorf("to read: %q, want %q", got, want)
	}
	if got, want := titles(home.Files), []string{"not read yet", "scan.pdf"}; !slices.Equal(got, want) {
		t.Errorf("files: %q, want %q", got, want)
	}
}

func TestUpNextGoesOnWithWhatIsUnderway(t *testing.T) {
	l := newLibrary(t)
	watched := func(show *domain.Entity, number int, aired string, done bool) uuid.UUID {
		id := l.put(domain.Entity{Type: domain.TypeEpisode, Title: fmt.Sprint(show.Title, " ", number), ParentID: &show.ID,
			Properties: domain.Fields(domain.EpisodeProperties{Season: 1, Number: number, Done: done}),
			Metadata:   domain.Fields(domain.EpisodeMetadata{Aired: domain.Date(aired)})})
		return id
	}
	l.item("book", "Not begun", map[string]any{"status": "want"})
	l.item("game", "Hades", map[string]any{"status": "in_progress"})
	weekly := l.item("show", "Weekly", map[string]any{"status": "in_progress"})
	watched(weekly, 1, "2022-02-18", true)
	watched(weekly, 2, "2999-01-01", false)
	l.item("book", "Dune", map[string]any{"status": "in_progress"})
	binged := l.item("show", "Binged", map[string]any{"status": "in_progress"})
	first := watched(binged, 1, "2022-02-18", false)
	watched(binged, 2, "2022-02-25", false)
	watched(binged, 3, "2999-01-01", false)

	says := func(list []UpNextItem) string {
		var out []string
		for _, u := range list {
			line := u.Item.Title
			if u.NextEpisode != nil {
				line = u.NextEpisode.Title
			}
			if u.FollowingEpisode != nil {
				line += " then " + u.FollowingEpisode.Title
			}
			out = append(out, line)
		}
		slices.Sort(out)
		return strings.Join(out, ", ")
	}
	all, err := l.UpNext(owner)
	l.ok(err)
	if got, want := says(all), "Binged 1 then Binged 2, Dune, Hades, Weekly 2"; got != want {
		t.Errorf("up next: %s, want %s", got, want)
	}
	if got, want := says(l.home().UpNext), "Binged 1 then Binged 2, Dune, Hades"; got != want {
		t.Errorf("up next on Home: %s, want %s", got, want)
	}
	_, err = l.SetEpisodeDone(owner, first, true)
	l.ok(err)
	if got, want := says(l.home().UpNext), "Binged 2, Dune, Hades"; got != want {
		t.Errorf("after watching one: %s, want %s", got, want)
	}
}

func TestANewLibraryIsEmptyUntilItHoldsSomething(t *testing.T) {
	l := newLibrary(t)
	ai := domain.WithPrincipal(context.Background(), domain.Principal{Actor: domain.Actor{Kind: domain.ActorClient, ID: "client", Label: "Client"}})
	check := func(when string, forOwner, forAI bool) {
		t.Helper()
		seen, err := l.Home(ai, "")
		l.ok(err)
		if got := l.home().Empty; got != forOwner || seen.Empty != forAI {
			t.Errorf("%s: empty for the owner %v, want %v; for an AI %v, want %v", when, got, forOwner, seen.Empty, forAI)
		}
	}
	check("new", true, true)
	diary, err := l.CreateEntity(owner, CreateEntityInput{Type: "note", Title: "Diary", Locked: true})
	l.ok(err)
	check("with a locked note", false, true)
	l.trash(diary.ID)
	check("with the note in the trash", true, true)
	l.item("artist", "Nina Simone", nil)
	check("with something Home doesn't show", false, false)
}

func TestTasksMoveToAnotherDayTogether(t *testing.T) {
	l := newLibrary(t)
	bins := l.item("task", "Bins", map[string]any{"due_date": "2026-05-01", "due_time": "08:00", "repeat": "weekly"})
	call := l.item("task", "Call", map[string]any{"due_date": "2026-05-02"})
	gone := l.item("task", "Gone", map[string]any{"due_date": "2026-05-02"})
	note := l.item("note", "Plan", nil)
	l.trash(gone.ID)
	due := func() string {
		return fmt.Sprint(l.get(bins.ID).Properties["due_date"], " ", l.get(bins.ID).Properties["due_time"], ", ", l.get(call.ID).Properties["due_date"])
	}

	if _, err := l.RescheduleTasks(owner, []DueChange{{bins.ID, "2026-05-10"}, {note.ID, "2026-05-10"}}); domain.ReasonOf(err) != domain.BadInput {
		t.Errorf("a note took a due date: %v", err)
	}
	if got := due(); got != "2026-05-01 08:00, 2026-05-02" {
		t.Fatalf("a refused move left %s", got)
	}
	moved, err := l.RescheduleTasks(owner, []DueChange{{bins.ID, "2026-05-10"}, {gone.ID, "2026-05-10"}, {call.ID, "2026-05-10"}})
	l.ok(err)
	if got := due(); got != "2026-05-10 08:00, 2026-05-10" || len(moved) != 2 {
		t.Errorf("moved %d: %s", len(moved), got)
	}
}
