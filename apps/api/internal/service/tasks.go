package service

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type TasksPage struct {
	Tasks []domain.EntitySummary `json:"tasks" of:"task"`
	Total int                    `json:"total" doc:"How many tasks match, not only the ones listed here."`
}

type TasksQuery struct {
	Done     bool
	When     domain.TaskWhen
	TimeZone string
	Limit    int
	Offset   int
}

func (s *Service) ListTasks(ctx context.Context, q TasksQuery) (*TasksPage, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := s.zoneFor(ctx, q.TimeZone)
	if err != nil {
		return nil, err
	}
	of := store.TaskFilter{Done: q.Done, When: q.When, Today: time.Now().In(zone).Format(time.DateOnly)}
	limit, offset := pageOf(q.Limit, q.Offset)
	page := &TasksPage{}
	if page.Tasks, err = view.Tasks(ctx, of, limit, offset); err != nil {
		return nil, err
	}
	page.Total, err = view.CountTasks(ctx, of)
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
		moveTo := func(to time.Time, day int) (*domain.Entity, error) {
			moved, err := change(func(t *domain.TaskProperties) {
				t.Done, t.CompletedAt, t.DueDate = false, "", domain.Date(to.Format(time.DateOnly))
			})
			if err != nil || to.Day() >= day {
				return moved, err
			}
			if err := tx.ChangeMetadata(ctx, id, domain.Edit(func(t *domain.TaskMetadata) error { t.RepeatDay = day; return nil })); err != nil {
				return nil, err
			}
			return tx.GetEntity(ctx, id, false)
		}
		repeatDay := domain.Read[domain.TaskMetadata](cur.Metadata).RepeatDay
		if !done {
			if back, err := due.Time(); err == nil && task.Repeat != "" && due != task.DueDate {
				return moveTo(back, repeatDayOf(task, repeatDay))
			}
			return change(func(t *domain.TaskProperties) { t.Done, t.CompletedAt = false, "" })
		}
		next, day, repeats := nextDue(task, repeatDay)
		if !repeats {
			return change(func(t *domain.TaskProperties) {
				t.Done, t.CompletedAt = true, domain.Instant(time.Now().UTC().Format(time.RFC3339))
			})
		}
		return moveTo(next, day)
	})
}

func repeatDayOf(t domain.TaskProperties, kept int) int {
	due, err := t.DueDate.Time()
	if err != nil || (t.Repeat != domain.RepeatMonthly && t.Repeat != domain.RepeatYearly) {
		return 0
	}
	return max(due.Day(), kept)
}

type DueChange struct {
	ID      uuid.UUID   `json:"id"`
	DueDate domain.Date `json:"due_date"`
}

const mostRescheduled = 1000

func (s *Service) RescheduleTasks(ctx context.Context, changes []DueChange) ([]*domain.Entity, error) {
	moved := []*domain.Entity{}
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		if len(changes) > mostRescheduled {
			return domain.Invalid("tasks", "at most %d at a time", mostRescheduled)
		}
		for _, to := range changes {
			cur, err := tx.GetEntity(ctx, to.ID, false)
			if errors.Is(err, domain.ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if cur.Type != domain.TypeTask || to.DueDate == "" {
				return domain.Invalid("tasks", "each is the id of a task and the day it is due")
			}
			task, err := updateEntity(ctx, tx, to.ID, UpdateEntityInput{
				Properties: domain.Patch(cur.Properties, func(t *domain.TaskProperties) { t.DueDate = to.DueDate }),
			})
			if err != nil {
				return err
			}
			moved = append(moved, task)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, task := range moved {
		s.tell(live.Event{Type: live.Topic(task.Type), Action: live.Updated, Version: task.Version, Fields: []live.Part{live.Properties}}, task.ID, nil)
	}
	return moved, nil
}

func nextDue(t domain.TaskProperties, repeatDay int) (next time.Time, day int, repeats bool) {
	due, err := t.DueDate.Time()
	if err != nil || t.Repeat == "" {
		return next, 0, false
	}
	day = repeatDayOf(t, repeatDay)
	next = occurrenceDate(due, day, t.Repeat, max(1, t.RepeatEvery), 1)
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
