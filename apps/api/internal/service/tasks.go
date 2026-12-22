package service

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type TasksPage struct {
	Tasks []domain.EntitySummary `json:"tasks" of:"task"`
	Total int                    `json:"total" doc:"How many tasks match, not only the ones listed here."`
}

func (s *Service) ListTasks(ctx context.Context, done bool, limit, offset int) (*TasksPage, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	limit, offset = pageOf(limit, offset)
	page := &TasksPage{}
	if page.Tasks, err = view.Tasks(ctx, done, limit, offset); err != nil {
		return nil, err
	}
	page.Total, err = view.CountTasks(ctx, done)
	return page, err
}

func (s *Service) CompleteTask(ctx context.Context, id uuid.UUID, done bool, due domain.Date) (*domain.Entity, error) {
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		cur, err := tx.GetEntity(ctx, id, false)
		if err != nil {
			return nil, err
		}
		if cur.Type != domain.TypeTask {
			return nil, domain.Invalid("id", "not a task")
		}
		task := domain.Read[domain.TaskProperties](cur.Properties)
		if done && due != "" && due != task.DueDate {
			return cur, nil
		}
		change := func(set func(*domain.TaskProperties)) (*domain.Entity, error) {
			return updateEntity(ctx, tx, id, UpdateEntityInput{Properties: domain.Patch(cur.Properties, set)})
		}
		if !done {
			return change(func(t *domain.TaskProperties) { t.Done, t.CompletedAt = false, "" })
		}
		next, day, repeats := nextDue(task, domain.Read[domain.TaskMetadata](cur.Metadata).RepeatDay)
		if !repeats {
			return change(func(t *domain.TaskProperties) {
				t.Done, t.CompletedAt = true, domain.Instant(time.Now().UTC().Format(time.RFC3339))
			})
		}
		moved, err := change(func(t *domain.TaskProperties) { t.Done, t.DueDate = false, domain.Date(next.Format(time.DateOnly)) })
		if err != nil || next.Day() >= day {
			return moved, err
		}
		if err := tx.ChangeMetadata(ctx, id, domain.Edit(func(t *domain.TaskMetadata) error { t.RepeatDay = day; return nil })); err != nil {
			return nil, err
		}
		return tx.GetEntity(ctx, id, false)
	})
}

func nextDue(t domain.TaskProperties, repeatDay int) (next time.Time, day int, repeats bool) {
	due, err := t.DueDate.Time()
	if err != nil || t.Repeat == "" {
		return next, 0, false
	}
	byMonth := t.Repeat == domain.RepeatMonthly || t.Repeat == domain.RepeatYearly
	if day = due.Day(); byMonth {
		day = max(day, repeatDay)
	}
	next = occurrenceDate(due, day, t.Repeat, max(1, t.RepeatEvery), 1)
	if !byMonth {
		day = next.Day()
	}
	return next, day, t.RepeatUntil == "" || next.Format(time.DateOnly) <= string(t.RepeatUntil)
}

const (
	remindedLateFor = 24 * time.Hour
	remindedWithin  = 10 * time.Minute
)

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
	tasks, err := view.OpenTasksDueSince(ctx, now.UTC().AddDate(0, 0, -2).Format(time.DateOnly))
	if err != nil {
		return err
	}
	zone := s.ownersZone(ctx)
	for _, t := range tasks {
		task := domain.Read[domain.TaskProperties](t.Properties)
		due, ok := dueAt(task, zone)
		late := now.Sub(due)
		if !ok || late < 0 || late >= remindedLateFor || (late >= remindedWithin && t.UpdatedAt.After(due)) {
			continue
		}
		stored := false
		if err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
			stored, err = tx.NotifyOnce(ctx, domain.Notification{
				Kind: domain.NotifyReminder, Title: t.Title, EntityID: &t.ID,
				Body: fmt.Sprintf("Due %s %s", task.DueDate, task.DueTime),
			})
			return err
		}); err != nil {
			return err
		}
		if stored {
			s.announce(live.Notifications, t.ID, nil, live.Created)
			s.wakePhones(push.New)
		}
	}
	return nil
}

func taskZone(t domain.TaskProperties, owners *time.Location) *time.Location {
	if own, err := time.LoadLocation(t.TimeZone); err == nil && t.TimeZone != "" {
		return own
	}
	return owners
}

func dueAt(t domain.TaskProperties, owners *time.Location) (time.Time, bool) {
	at, err := time.ParseInLocation("2006-01-02 15:04", string(t.DueDate)+" "+string(t.DueTime), taskZone(t, owners))
	return at, err == nil
}
