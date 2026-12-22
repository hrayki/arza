package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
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
