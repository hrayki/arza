package service

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type Day struct {
	Date     domain.Date            `json:"date"`
	TimeZone string                 `json:"time_zone" doc:"The IANA time zone the day is in."`
	Schedule []ScheduleItem         `json:"schedule" doc:"Its events, and the tasks due on it."`
	Done     []domain.EntitySummary `json:"done" of:"task" doc:"Tasks completed on it that were due on another day or had none."`
	Finished []domain.EntitySummary `json:"finished" doc:"The titles and articles finished on it."`
	Notes    []NoteCard             `json:"notes" doc:"The notes begun on it."`
	Photos   []PhotoItem            `json:"photos" doc:"The photos and videos taken on it, the first ones first. Their day is in the time_zone setting."`
}

const (
	dayTasks  = 100
	dayPhotos = 300
)

func dayIn(zone *time.Location, day time.Time) store.Span {
	begins := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone)
	return store.Span{From: begins, To: begins.AddDate(0, 0, 1)}
}

func (s *Service) GetDay(ctx context.Context, date domain.Date, timeZone string) (*Day, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	zone, err := s.zoneFor(ctx, timeZone)
	if err != nil {
		return nil, err
	}
	at, err := date.Time()
	if err != nil {
		return nil, domain.Invalid("date", "must be a date like 2026-12-31")
	}
	day := &Day{Date: date, TimeZone: zone.String(), Schedule: []ScheduleItem{}, Done: []domain.EntitySummary{}, Photos: []PhotoItem{}}

	owners := s.ownersZone(ctx)
	planned, err := schedule(ctx, view, at, at, zones{owners: owners, shown: zone})
	if err != nil {
		return nil, err
	}
	span := dayIn(zone, at)
	due := map[uuid.UUID]bool{}
	for _, it := range planned {
		if it.Item.Type == domain.TypeTask && it.Date != date || it.overBy(span.From) {
			continue
		}
		day.Schedule = append(day.Schedule, it)
		due[it.Item.ID] = true
	}

	done, err := view.TasksCompletedIn(ctx, span, dayTasks)
	if err != nil {
		return nil, err
	}
	for _, task := range done {
		if !due[task.ID] {
			day.Done = append(day.Done, task)
		}
	}
	if day.Finished, err = view.TitlesFinishedOn(ctx, date); err != nil {
		return nil, err
	}
	starts, err := view.NotesWrittenIn(ctx, span, excerptReads)
	if err != nil {
		return nil, err
	}
	if day.Notes, err = noteCards(ctx, view, starts); err != nil {
		return nil, err
	}
	day.Photos, err = s.photosTakenIn(ctx, view, []store.Span{dayIn(owners, at)}, dayPhotos)
	slices.Reverse(day.Photos)
	return day, err
}
