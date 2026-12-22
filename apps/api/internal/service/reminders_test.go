package service

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/hrayki/arza/apps/api/internal/config"
	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/storage"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (l *testLibrary) zone(name string) *time.Location {
	l.t.Helper()
	l.ok(l.UpdateSettings(owner, SettingsChange{TimeZone: &name}))
	zone, err := time.LoadLocation(name)
	l.ok(err)
	return zone
}

func (l *testLibrary) reminded() string {
	l.t.Helper()
	return l.one(`SELECT group_concat(body, ' | ') FROM (SELECT body FROM notifications ORDER BY created_at, id)`)
}

func (l *testLibrary) changedAt(id string, at time.Time) {
	l.t.Helper()
	l.sql(`UPDATE entities SET updated_at = ? WHERE id = ?`, domain.Timestamp(at), id)
}

func clock(t *testing.T, at string, zone *time.Location) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation("2006-01-02 15:04:05", at, zone)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestReminders(t *testing.T) {
	due := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		changed, now time.Time
		want         string
	}{
		"a minute late":                         {due.Add(-time.Hour), due.Add(time.Minute), "Due at 18:00"},
		"not due yet":                           {due.Add(-time.Hour), due.Add(-time.Minute), ""},
		"the server was off for two hours":      {due.Add(-time.Hour), due.Add(2 * time.Hour), "Due at 18:00"},
		"the server was off past midnight":      {due.Add(-time.Hour), due.Add(6 * time.Hour), "Due yesterday at 18:00"},
		"the server was off for two days":       {due.Add(-time.Hour), due.Add(48 * time.Hour), ""},
		"written down hours after it was due":   {due.Add(3 * time.Hour), due.Add(3*time.Hour + time.Minute), ""},
		"written down minutes after it was due": {due.Add(5 * time.Minute), due.Add(6 * time.Minute), "Due at 18:00"},
	} {
		l := newLibrary(t)
		l.zone("Asia/Tokyo")
		task := l.item("task", "Call", map[string]any{"due_date": "2026-03-02", "due_time": "18:00"})
		l.changedAt(task.ID.String(), c.changed)
		for range 3 {
			l.ok(l.remind(context.Background(), c.now))
		}
		if got := l.reminded(); got != c.want {
			t.Errorf("%s: reminded %q, want %q", name, got, c.want)
		}
	}
}

func TestEventReminders(t *testing.T) {
	timed := func(start string, minutes int) map[string]any {
		return map[string]any{"start": start, "remind_minutes_before": minutes, "location": "Second street"}
	}
	allDay := func(day string, minutes int) map[string]any {
		return map[string]any{"all_day": true, "start_date": day, "remind_minutes_before": minutes}
	}
	const three = "2026-12-22T14:00:00Z"
	for name, c := range map[string]struct {
		event        map[string]any
		changed, now string
		want         string
	}{
		"sent on the next tick":              {timed(three, 10), "", "2026-12-22 14:50:40", "At 15:00 · Second street"},
		"not yet":                            {timed(three, 10), "", "2026-12-22 14:49:59", ""},
		"at the start":                       {timed(three, 0), "", "2026-12-22 15:00:40", "At 15:00 · Second street"},
		"the server was down a little":       {timed(three, 10), "", "2026-12-22 15:05:00", "Started at 15:00 · Second street"},
		"the server was down too long":       {timed(three, 10), "", "2026-12-22 15:15:00", ""},
		"an hour before":                     {timed(three, 60), "", "2026-12-22 14:00:20", "At 15:00 · Second street"},
		"an hour and a half before":          {timed(three, 90), "", "2026-12-22 13:30:20", "At 15:00 · Second street"},
		"a day before":                       {timed(three, 1440), "", "2026-12-21 15:00:20", "Tomorrow at 15:00 · Second street"},
		"a week before":                      {timed(three, 10080), "", "2026-12-15 15:00:20", "Tuesday 22 December at 15:00 · Second street"},
		"just before midnight":               {timed("2026-12-22T23:05:00Z", 10), "", "2026-12-22 23:55:30", "At 00:05 · Second street"},
		"no reminder asked for":              {map[string]any{"start": three}, "", "2026-12-22 15:00:00", ""},
		"written down after the moment":      {timed(three, 60), "2026-12-22 14:30:00", "2026-12-22 14:31:00", ""},
		"written down right after it":        {timed(three, 60), "2026-12-22 14:05:00", "2026-12-22 14:06:00", "At 15:00 · Second street"},
		"moved into the past":                {timed("2026-12-21T14:00:00Z", 10), "2026-12-22 14:00:00", "2026-12-22 14:01:00", ""},
		"the first time the clocks say 2:30": {map[string]any{"start": "2026-10-25T00:30:00Z", "remind_minutes_before": 0}, "", "2026-10-25 00:30:30Z", "At 02:30"},
		"all day, on the day":                {allDay("2026-12-22", 0), "", "2026-12-22 09:00:30", "Today"},
		"all day, not before nine":           {allDay("2026-12-22", 0), "", "2026-12-22 08:59:00", ""},
		"all day, the day before":            {allDay("2026-12-22", 1440), "", "2026-12-21 09:00:30", "Tomorrow"},
		"all day, a week before":             {allDay("2026-12-22", 10080), "", "2026-12-15 09:00:30", "Tuesday 22 December"},
		"all day, the server was down":       {allDay("2026-12-22", 0), "", "2026-12-22 23:59:00", "Today"},
		"all day, and the day is over":       {allDay("2026-12-22", 0), "", "2026-12-23 00:00:00", ""},
		"all day, written down that evening": {allDay("2026-12-22", 0), "2026-12-22 20:00:00", "2026-12-22 20:01:00", ""},
	} {
		l := newLibrary(t)
		berlin := l.zone("Europe/Berlin")
		event := l.item("event", "Dentist", c.event)
		changed := "2026-12-01 12:00:00"
		if c.changed != "" {
			changed = c.changed
		}
		l.changedAt(event.ID.String(), clock(t, changed, berlin))
		zone := berlin
		if strings.HasSuffix(c.now, "Z") {
			zone = time.UTC
		}
		for range 3 {
			l.ok(l.remind(context.Background(), clock(t, strings.TrimSuffix(c.now, "Z"), zone)))
		}
		if got := l.reminded(); got != c.want {
			t.Errorf("%s: reminded %q, want %q", name, got, c.want)
		}
	}
}

func TestARepeatingEventRemindsEveryTimeByTheOwnersClock(t *testing.T) {
	for name, c := range map[string]struct {
		event    map[string]any
		from, to string
		want     string
	}{
		"weekly, over the night the clocks go back": {
			map[string]any{"start": "2026-10-19T07:00:00Z", "repeat": "weekly", "remind_minutes_before": 30},
			"2026-10-19 00:00:00", "2026-11-02 23:00:00",
			"10-19 08:30 At 09:00, 10-26 08:30 At 09:00, 11-02 08:30 At 09:00",
		},
		"all day, the day before the clocks go forward": {
			map[string]any{"all_day": true, "start_date": "2027-03-28", "repeat": "daily", "repeat_until": "2027-03-29", "remind_minutes_before": 1440},
			"2027-03-26 00:00:00", "2027-03-30 00:00:00",
			"03-27 09:00 Tomorrow, 03-28 09:00 Tomorrow",
		},
	} {
		l := newLibrary(t)
		berlin := l.zone("Europe/Berlin")
		event := l.item("event", "Class", c.event)
		l.changedAt(event.ID.String(), clock(t, "2026-10-01 00:00:00", berlin))
		var sent []string
		for now := clock(t, c.from, berlin); now.Before(clock(t, c.to, berlin)); now = now.Add(10 * time.Minute) {
			l.ok(l.remind(context.Background(), now))
			list, err := l.ListNotifications(owner)
			l.ok(err)
			if len(list) > len(sent) {
				sent = append(sent, now.Format("01-02 15:04 ")+list[0].Body)
			}
		}
		if got := strings.Join(sent, ", "); got != c.want {
			t.Errorf("%s: reminded\n%s\nwant\n%s", name, got, c.want)
		}
	}
}

func TestAnEventRemindsOnceForEachTimeItIsSetFor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLibrary(t)
		defer l.db.Close()
		start := time.Now().UTC().Add(time.Hour)
		at := func(after time.Duration) string { return start.Add(after).Format(time.RFC3339) }
		event := l.item("event", "Dentist", map[string]any{"start": at(0), "remind_minutes_before": 30})
		set := func(in UpdateEntityInput) {
			t.Helper()
			_, err := l.UpdateEntity(owner, event.ID, in)
			l.ok(err)
		}
		props := func(p map[string]any) UpdateEntityInput { return UpdateEntityInput{Properties: p} }
		check := func(after string, want int) {
			t.Helper()
			synctest.Sleep(time.Minute)
			l.ok(l.remind(context.Background(), time.Now()))
			list, err := l.ListNotifications(owner)
			l.ok(err)
			if len(list) != want {
				t.Fatalf("%s: %d reminders, want %d", after, len(list), want)
			}
		}
		synctest.Sleep(30 * time.Minute)
		check("when it was due", 1)
		title := "Dentist, again"
		set(UpdateEntityInput{Title: &title})
		check("after a new title", 1)
		set(props(map[string]any{"start": at(2 * time.Minute), "end": nil}))
		check("moved two minutes later", 2)
		set(props(map[string]any{"start": at(0), "end": nil}))
		check("and back", 2)
		set(props(map[string]any{"remind_minutes_before": 10}))
		check("asked for ten minutes, before that time", 2)
		synctest.Sleep(time.Until(start.Add(-10 * time.Minute)))
		check("ten minutes before", 3)
		_, err := l.DeleteEntity(owner, event.ID)
		l.ok(err)
		_, err = l.RestoreEntity(owner, event.ID)
		l.ok(err)
		check("deleted and restored", 3)

		later := l.item("event", "Lunch", map[string]any{"start": at(time.Hour), "remind_minutes_before": 30})
		_, err = l.DeleteEntity(owner, later.ID)
		l.ok(err)
		synctest.Sleep(time.Hour)
		_, err = l.RestoreEntity(owner, later.ID)
		l.ok(err)
		check("restored long after the moment passed", 3)
	})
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

func TestAnUpgradeDoesNotSendARemindedTaskAgain(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "arza.db")
	schema, err := os.ReadFile("../db/testdata/schema-v6.sql")
	if err != nil {
		t.Fatal(err)
	}
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	id := domain.NewID().String()
	for _, statement := range []string{
		string(schema), "PRAGMA user_version = 6",
		`INSERT INTO entities (id, type, title, properties, metadata, created_at, updated_at) VALUES
			('` + id + `', 'task', 'Call', '{"due_date":"2026-03-02","due_time":"18:00"}', '{}', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO notifications (id, kind, title, body, entity_id, created_at) VALUES
			('01960000-0000-7000-8000-000000000001', 'reminder', 'Call', 'Due 2026-03-02 18:00', '` + id + `', '2026-02-01T18:00:00Z'),
			('01960000-0000-7000-8000-000000000002', 'reminder', 'Call', 'Due 2026-03-02 18:00', '` + id + `', '2026-03-02T18:00:00Z')`,
	} {
		if _, err := old.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	upgraded, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { upgraded.Close() })
	mgr, err := storage.New(dir, storage.S3Config{})
	if err != nil {
		t.Fatal(err)
	}
	l := &testLibrary{New(config.Config{DataDir: dir}, store.New(upgraded), mgr, live.NewHub(), nil), t, upgraded}
	l.ok(l.remind(context.Background(), time.Date(2026, 3, 2, 18, 1, 0, 0, time.UTC)))
	if n := l.one(`SELECT count(*) FROM notifications`); n != "2" {
		t.Fatalf("%s reminders after the upgrade, want the two from before", n)
	}
}

func TestAnImportDoesNotSendARemindedItemAgain(t *testing.T) {
	now := time.Date(2026, 3, 2, 18, 1, 0, 0, time.UTC)
	source := newLibrary(t)
	task := source.item("task", "Call", map[string]any{"due_date": "2026-03-02", "due_time": "18:00"})
	event := source.item("event", "Dinner", map[string]any{"start": "2026-03-02T18:30:00Z", "remind_minutes_before": 30})
	source.changedAt(task.ID.String(), now.Add(-time.Hour))
	source.changedAt(event.ID.String(), now.Add(-time.Hour))
	source.ok(source.remind(context.Background(), now))
	var export bytes.Buffer
	source.ok(source.ExportZip(owner, &export))

	older := func(manifest string) string {
		before, rest, found := strings.Cut(manifest, `,"occasion":"2026-03-02 18:00"`)
		if !found {
			t.Fatalf("the export doesn't say what was reminded of:\n%s", manifest)
		}
		return strings.Replace(before+rest, `"body":"Due at 18:00"`, `"body":"Due 2026-03-02 18:00"`, 1)
	}
	for name, export := range map[string][]byte{"this version's": export.Bytes(), "an older one": rewritten(t, export.Bytes(), older)} {
		l := newLibrary(t)
		_, err := l.ImportZip(owner, bytes.NewReader(export))
		l.ok(err)
		l.ok(l.remind(context.Background(), now.Add(time.Minute)))
		if n := l.one(`SELECT count(*) FROM notifications`); n != "2" {
			t.Errorf("after importing %s export there are %s reminders (%s), want the two it came with", name, n, l.reminded())
		}
	}
}

func rewritten(t *testing.T, export []byte, change func(manifest string) string) []byte {
	t.Helper()
	in, err := zip.NewReader(bytes.NewReader(export), int64(len(export)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range in.File {
		content := unzipped(t, f)
		if f.Name == "manifest.json" {
			content = change(content)
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func unzipped(t *testing.T, f *zip.File) string {
	t.Helper()
	r, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheCalendarFileRemindsWhenTheAppDoes(t *testing.T) {
	l := newLibrary(t)
	for title, props := range map[string]map[string]any{
		"ten":        {"start": "2026-03-02T18:00:00Z", "remind_minutes_before": 10},
		"on time":    {"start": "2026-03-02T18:00:00Z", "remind_minutes_before": 0},
		"that day":   {"all_day": true, "start_date": "2026-03-02", "remind_minutes_before": 0},
		"day before": {"all_day": true, "start_date": "2026-03-02", "remind_minutes_before": 1440},
		"silent":     {"start": "2026-03-02T18:00:00Z"},
	} {
		l.item("event", title, props)
	}
	var export bytes.Buffer
	l.ok(l.ExportReadableZip(owner, &export))
	in, err := zip.NewReader(bytes.NewReader(export.Bytes()), int64(export.Len()))
	l.ok(err)
	got := map[string]string{}
	for _, f := range in.File {
		if f.Name != "calendar.ics" {
			continue
		}
		for _, event := range strings.Split(unzipped(t, f), "BEGIN:VEVENT")[1:] {
			_, title, _ := strings.Cut(event, "SUMMARY:")
			title, _, _ = strings.Cut(title, "\r\n")
			_, alarm, _ := strings.Cut(event, "BEGIN:VALARM\r\n")
			alarm, _, _ = strings.Cut(alarm, "END:VALARM")
			got[title] = strings.ReplaceAll(alarm, "\r\n", " ")
		}
	}
	for title, trigger := range map[string]string{"ten": "-PT10M", "on time": "PT0M", "that day": "PT9H", "day before": "-PT15H"} {
		if want := "ACTION:DISPLAY DESCRIPTION:" + title + " TRIGGER:" + trigger + " "; got[title] != want {
			t.Errorf("%s has the alarm %q, want %q", title, got[title], want)
		}
	}
	if got["silent"] != "" || len(got) != 5 {
		t.Errorf("the events have the alarms %q", got)
	}
}

func TestOldNotificationsAreClearedAway(t *testing.T) {
	l := newLibrary(t)
	now := time.Now()
	for age, body := range map[int]string{91: "old", 89: "recent"} {
		l.sql(`INSERT INTO notifications (id, kind, title, body, created_at, read_at) VALUES (?, 'reminder', 'Call', ?, ?, ?)`,
			domain.NewID().String(), body, domain.Timestamp(now.AddDate(0, 0, -age)), domain.Timestamp(now))
	}
	l.ok(l.RunMaintenance(context.Background(), now))
	if got := l.reminded(); got != "recent" {
		t.Fatalf("after the cleanup there is %q", got)
	}
}
