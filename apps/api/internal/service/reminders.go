package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const (
	taskUsefulFor  = 24 * time.Hour
	eventUsefulFor = 15 * time.Minute
	writtenAfter   = 10 * time.Minute
	allDayStartsAt = 9
)

type reminder struct {
	item      domain.EntitySummary
	occasion  string
	at, until time.Time
	words     func(now time.Time) string
}

func (s *Service) runReminders(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		if err := s.remind(ctx, time.Now()); err != nil && ctx.Err() == nil {
			s.log.Warn("check the reminders; trying again in a minute", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (s *Service) remind(ctx context.Context, now time.Time) error {
	view, err := s.library.View(access.AsServer(ctx))
	if err != nil {
		return err
	}
	since := now.UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	tasks, err := view.OpenTasksDueSince(ctx, since)
	if err != nil {
		return err
	}
	events, err := view.EventsWithReminders(ctx, since)
	if err != nil {
		return err
	}
	zone := s.ownersZone(ctx)
	var all []reminder
	for _, t := range tasks {
		all = append(all, taskReminders(t, zone)...)
	}
	for _, e := range events {
		all = append(all, eventReminders(e, now, zone)...)
	}
	for _, r := range all {
		if err := s.send(ctx, r, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) send(ctx context.Context, r reminder, now time.Time) error {
	late := now.Sub(r.at)
	if late < 0 || !now.Before(r.until) || (late >= writtenAfter && r.item.UpdatedAt.After(r.at)) {
		return nil
	}
	added := false
	if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		added, err = tx.InsertNotification(ctx, store.Notification{
			Occasion: r.occasion,
			Notification: domain.Notification{
				ID: domain.NewID(), Kind: domain.NotifyReminder, Title: r.item.Title, Body: r.words(now), EntityID: &r.item.ID, CreatedAt: now,
			},
		})
		return err
	}); err != nil || !added {
		return err
	}
	s.announce(live.Notifications, r.item.ID, nil, live.Created)
	s.wakePhones(push.New)
	return nil
}

func taskReminders(t domain.EntitySummary, owners *time.Location) []reminder {
	task := domain.Read[domain.TaskProperties](t.Properties)
	due, ok := dueAt(task, owners)
	if !ok {
		return nil
	}
	return []reminder{{
		item:     t,
		occasion: fmt.Sprintf("%s %s", task.DueDate, task.DueTime),
		at:       due,
		until:    due.Add(taskUsefulFor),
		words: func(now time.Time) string {
			at, day := due.In(owners), ""
			if dateOf(at).Before(dateOf(now.In(owners))) {
				day = "yesterday "
			}
			return "Due " + day + "at " + at.Format("15:04")
		},
	}}
}

func eventReminders(e domain.EntitySummary, now time.Time, owners *time.Location) []reminder {
	event := domain.Read[domain.EventProperties](e.Properties)
	if event.RemindMinutesBefore == nil {
		return nil
	}
	minutes := *event.RemindMinutesBefore
	before := time.Duration(minutes) * time.Minute
	first, last := dateOf(now.In(owners)).AddDate(0, 0, -1), dateOf(now.Add(before).In(owners)).AddDate(0, 0, 1)
	place := ""
	if at := strings.TrimSpace(event.Location); at != "" {
		place = " · " + at
	}
	var out []reminder
	for _, occurrence := range expandEvent(e, first, last, owners) {
		if event.AllDay {
			day, err := occurrence.Date.Time()
			if err != nil {
				continue
			}
			out = append(out, reminder{
				item:     e,
				occasion: fmt.Sprintf("%s %d", occurrence.Date, minutes),
				at:       time.Date(day.Year(), day.Month(), day.Day(), allDayStartsAt, -minutes, 0, 0, owners),
				until:    time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, owners),
				words:    func(now time.Time) string { return dayName(day, dateOf(now.In(owners))) + place },
			})
			continue
		}
		start, err := occurrence.Start.Time()
		if err != nil {
			continue
		}
		out = append(out, reminder{
			item:     e,
			occasion: fmt.Sprintf("%s %d", occurrence.Start, minutes),
			at:       start.Add(-before),
			until:    start.Add(eventUsefulFor),
			words:    func(now time.Time) string { return startWords(start.In(owners), now.In(owners)) + place },
		})
	}
	return out
}

func startWords(start, now time.Time) string {
	clock := start.Format("15:04")
	today, day := dateOf(now), dateOf(start)
	switch {
	case now.Sub(start) >= time.Minute:
		return "Started at " + clock
	case start.Sub(now) <= time.Hour || day.Equal(today):
		return "At " + clock
	}
	return dayName(day, today) + " at " + clock
}

func dayName(day, today time.Time) string {
	switch {
	case day.Equal(today):
		return "Today"
	case day.Equal(today.AddDate(0, 0, 1)):
		return "Tomorrow"
	}
	return day.Format("Monday 2 January")
}
