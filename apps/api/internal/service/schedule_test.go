package service

import (
	"testing"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func day(s string) time.Time {
	t, _ := time.Parse("2006-01-02", s)
	return t
}

func dates(items []ScheduleItem) []string {
	out := []string{}
	for _, it := range items {
		out = append(out, it.Date)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMonthlyRepeatKeepsToTheEndOfShortMonths(t *testing.T) {
	bill := domain.EntitySummary{Properties: map[string]any{"all_day": true, "start_date": "2027-01-31", "repeat": "monthly"}}
	got := dates(expandEvent(bill, day("2027-01-01"), day("2027-05-31"), time.UTC))
	want := []string{"2027-01-31", "2027-02-28", "2027-03-31", "2027-04-30", "2027-05-31"}
	if !equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if next := advanceDate(day("2027-01-31"), "monthly", 1).Format("2006-01-02"); next != "2027-02-28" {
		t.Fatalf("a monthly task due 31 Jan moved to %s", next)
	}
}

func TestEventsThatStartedBeforeTheWindowStillShow(t *testing.T) {
	trip := domain.EntitySummary{Properties: map[string]any{"all_day": true, "start_date": "2026-11-28", "end_date": "2026-12-03"}}
	if got := dates(expandEvent(trip, day("2026-12-01"), day("2026-12-31"), time.UTC)); !equal(got, []string{"2026-11-28"}) {
		t.Fatalf("a trip ending inside the window: got %v", got)
	}
	if got := expandEvent(trip, day("2026-12-04"), day("2026-12-31"), time.UTC); len(got) != 0 {
		t.Fatalf("a trip that ended before the window shows: %v", dates(got))
	}
	overnight := domain.EntitySummary{Properties: map[string]any{"start": "2026-11-30T22:00:00Z", "end": "2026-12-01T02:00:00Z"}}
	if got := dates(expandEvent(overnight, day("2026-12-01"), day("2026-12-01"), time.UTC)); !equal(got, []string{"2026-11-30"}) {
		t.Fatalf("an event running past midnight: got %v", got)
	}
	daily := domain.EntitySummary{Properties: map[string]any{"all_day": true, "start_date": "2023-01-01", "repeat": "daily"}}
	if got := dates(expandEvent(daily, day("2026-12-01"), day("2026-12-03"), time.UTC)); !equal(got, []string{"2026-12-01", "2026-12-02", "2026-12-03"}) {
		t.Fatalf("a daily event that started years ago: got %v", got)
	}
}

func TestRepeatingEventKeepsItsClockTimeAcrossClockChanges(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	class := domain.EntitySummary{Properties: map[string]any{"start": "2026-10-19T07:00:00Z", "end": "2026-10-19T08:00:00Z", "repeat": "weekly"}}
	got := expandEvent(class, day("2026-10-19"), day("2026-10-27"), berlin)
	if len(got) != 2 {
		t.Fatalf("got %d occurrences, want 2", len(got))
	}
	if got[0].Start != "2026-10-19T07:00:00Z" || got[1].Start != "2026-10-26T08:00:00Z" {
		t.Fatalf("a 09:00 class moved: %s then %s", got[0].Start, got[1].Start)
	}
}
