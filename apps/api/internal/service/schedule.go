package service

import (
	"bytes"
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type ScheduleItem struct {
	Item       domain.EntitySummary `json:"item" of:"event,task"`
	Date       domain.Date          `json:"date,omitempty" doc:"The day it is on, or a task's due date. Missing for a task without one."`
	Start      domain.Instant       `json:"start,omitempty" doc:"When this occurrence of a timed event starts."`
	End        domain.Instant       `json:"end,omitempty" doc:"When this occurrence of a timed event ends."`
	Occurrence bool                 `json:"occurrence,omitempty" doc:"True for a repeat after the first."`
}

func (i ScheduleItem) overBy(at time.Time) bool {
	start, err := i.Start.Time()
	if err != nil || !start.Before(at) {
		return false
	}
	end, err := i.End.Time()
	return err == nil && !end.After(at)
}

func (i ScheduleItem) clock() string {
	if i.Item.Type == domain.TypeTask {
		return string(domain.Read[domain.TaskProperties](i.Item.Properties).DueTime)
	}
	return string(i.Start)
}

func (s *Service) ListSchedule(ctx context.Context, fromDate, toDate, timeZone string) ([]ScheduleItem, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	loc, err := s.zoneFor(ctx, timeZone)
	if err != nil {
		return nil, err
	}
	fromT, toT, err := scheduleRange(fromDate, toDate, time.Now().In(loc))
	if err != nil {
		return nil, err
	}
	return schedule(ctx, view, fromT, toT, zones{owners: s.ownersZone(ctx), shown: loc})
}

type zones struct{ owners, shown *time.Location }

func schedule(ctx context.Context, view *store.Queries, from, to time.Time, in zones) ([]ScheduleItem, error) {
	days := store.Span{From: from.AddDate(0, 0, -2), To: to.AddDate(0, 0, 2)}
	items, err := view.ScheduleCandidates(ctx, from.Format(time.DateOnly), to.Format(time.DateOnly), days)
	if err != nil {
		return nil, err
	}
	out := []ScheduleItem{}
	for _, it := range items {
		if it.Type == domain.TypeTask {
			out = append(out, ScheduleItem{Item: it, Date: domain.Read[domain.TaskProperties](it.Properties).DueDate})
			continue
		}
		out = append(out, occurrences(it, from, to, in)...)
	}
	slices.SortStableFunc(out, func(a, b ScheduleItem) int {
		if (a.Date == "") != (b.Date == "") {
			return cmp.Compare(b.Date, a.Date)
		}
		return cmp.Or(
			cmp.Compare(a.Date, b.Date),
			cmp.Compare(a.clock(), b.clock()),
			a.Item.CreatedAt.Compare(b.Item.CreatedAt),
			bytes.Compare(a.Item.ID[:], b.Item.ID[:]),
		)
	})
	return out, nil
}

const maxScheduleYears = 2

func scheduleRange(from, to string, now time.Time) (time.Time, time.Time, error) {
	first, last := now.AddDate(0, 0, -7), now.AddDate(0, 1, 7)
	var err error
	if from != "" {
		if first, err = time.Parse(time.DateOnly, from); err != nil {
			return first, last, domain.Invalid("from", "must be a date like 2026-12-31")
		}
		if to == "" && first.After(now) {
			last = first.AddDate(0, 1, 7)
		}
	}
	if to != "" {
		if last, err = time.Parse(time.DateOnly, to); err != nil {
			return first, last, domain.Invalid("to", "must be a date like 2026-12-31")
		}
		if from == "" && last.Before(now) {
			first = last.AddDate(0, -1, -7)
		}
	}
	switch {
	case last.Before(first):
		return first, last, domain.Invalid("to", "is before from")
	case last.After(first.AddDate(maxScheduleYears, 0, 0)):
		return first, last, domain.Invalid("to", "a schedule covers at most %d years at a time", maxScheduleYears)
	}
	return dateOf(first), dateOf(last), nil
}

func occurrences(it domain.EntitySummary, from, to time.Time, in zones) []ScheduleItem {
	if in.owners.String() == in.shown.String() || domain.Read[domain.EventProperties](it.Properties).AllDay {
		return expandEvent(it, from, to, in.owners)
	}
	var out []ScheduleItem
	for _, o := range expandEvent(it, from.AddDate(0, 0, -2), to.AddDate(0, 0, 2), in.owners) {
		start, noStart := o.Start.Time()
		end, noEnd := o.End.Time()
		if noStart != nil || noEnd != nil {
			continue
		}
		first, last := dateOf(start.In(in.shown)), dateOf(end.In(in.shown))
		if first.After(to) || last.Before(from) {
			continue
		}
		o.Date = domain.Date(first.Format(time.DateOnly))
		out = append(out, o)
	}
	return out
}

func expandEvent(it domain.EntitySummary, fromT, toT time.Time, loc *time.Location) []ScheduleItem {
	ev := domain.Read[domain.EventProperties](it.Properties)
	every := max(1, ev.RepeatEvery)

	var baseDate, clock time.Time
	var dur time.Duration
	spanDays := 0
	if ev.AllDay {
		var err error
		if baseDate, err = ev.StartDate.Time(); err != nil {
			return nil
		}
		if last, err := ev.EndDate.Time(); err == nil && last.After(baseDate) {
			spanDays = int(last.Sub(baseDate).Hours() / 24)
		}
	} else {
		start, err := ev.Start.Time()
		if err != nil {
			return nil
		}
		dur = time.Hour
		if end, err := ev.End.Time(); err == nil && end.After(start) {
			dur = end.Sub(start)
		}
		clock = start.In(loc)
		baseDate = dateOf(clock)
		spanDays = int(dateOf(clock.Add(dur)).Sub(baseDate).Hours() / 24)
	}

	makeItem := func(d time.Time, repeated bool) ScheduleItem {
		si := ScheduleItem{Item: it, Date: domain.Date(d.Format(time.DateOnly)), Occurrence: repeated}
		if !ev.AllDay {
			start := time.Date(d.Year(), d.Month(), d.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, loc)
			if d.Equal(baseDate) {
				start = clock
			}
			si.Start = domain.Instant(start.UTC().Format(time.RFC3339))
			si.End = domain.Instant(start.Add(dur).UTC().Format(time.RFC3339))
		}
		return si
	}
	inWindow := func(d time.Time) bool {
		return !d.After(toT) && !d.AddDate(0, 0, spanDays).Before(fromT)
	}

	if ev.Repeat == "" {
		if inWindow(baseDate) {
			return []ScheduleItem{makeItem(baseDate, false)}
		}
		return nil
	}
	until, err := ev.RepeatUntil.Time()
	endless := err != nil
	first := 0
	if earliest := fromT.AddDate(0, 0, -spanDays); baseDate.Before(earliest) {
		days := int(earliest.Sub(baseDate).Hours() / 24)
		months := (earliest.Year()-baseDate.Year())*12 + int(earliest.Month()-baseDate.Month()) - 1
		switch ev.Repeat {
		case domain.RepeatDaily:
			first = days / every
		case domain.RepeatWeekly:
			first = days / (7 * every)
		case domain.RepeatMonthly:
			first = months / every
		case domain.RepeatYearly:
			first = months / (12 * every)
		}
		first = max(first, 0)
	}
	var out []ScheduleItem
	for i := first; i < first+800; i++ {
		cur := occurrenceDate(baseDate, baseDate.Day(), ev.Repeat, every, i)
		if cur.After(toT) || (!endless && cur.After(until)) {
			break
		}
		if inWindow(cur) {
			out = append(out, makeItem(cur, i > 0))
		}
	}
	return out
}

func dateOf(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func addMonths(d time.Time, months, day int) time.Time {
	first := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	lastDay := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(day, lastDay)-1)
}

func occurrenceDate(base time.Time, day int, repeat domain.Repeat, every, i int) time.Time {
	switch repeat {
	case domain.RepeatDaily:
		return base.AddDate(0, 0, every*i)
	case domain.RepeatWeekly:
		return base.AddDate(0, 0, 7*every*i)
	case domain.RepeatMonthly:
		return addMonths(base, every*i, day)
	case domain.RepeatYearly:
		return addMonths(base, 12*every*i, day)
	default:
		return base.AddDate(100*i, 0, 0)
	}
}
