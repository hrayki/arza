package httpapi

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type doneByID = struct {
	ID   string `path:"id"`
	Body struct {
		Done bool `json:"done"`
	}
}

type completionByID = struct {
	ID   string `path:"id"`
	Body struct {
		Done    bool        `json:"done"`
		DueDate domain.Date `json:"due_date,omitempty" doc:"The due date being completed. When a repeating task has already moved on from it, nothing changes. When reopening a repeating task, the day it goes back to."`
	}
}

func (s *Server) registerSchedule() {
	huma.Register(s.api, op("getHome", "GET /api/v1/home", "Read what matters now",
		"Today and the week ahead, what to go on with, and what was added and changed last."),
		func(ctx context.Context, in *struct {
			TZ string `query:"tz" doc:"IANA time zone the days are in. Defaults to the time_zone setting."`
		}) (*out[*service.Home], error) {
			res, err := s.svc.Home(ctx, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listSchedule", "GET /api/v1/schedule", "List events and tasks between two days", "Repeating events are listed once for each day they fall on."),
		func(ctx context.Context, in *struct {
			From string `query:"from" doc:"The first day, YYYY-MM-DD. Defaults to a week ago."`
			To   string `query:"to" doc:"The last day, YYYY-MM-DD. Defaults to five weeks ahead."`
			TZ   string `query:"tz" doc:"IANA time zone the days are in. Defaults to the time_zone setting."`
		}) (*out[[]service.ScheduleItem], error) {
			res, err := s.svc.ListSchedule(ctx, in.From, in.To, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("getDay", "GET /api/v1/days/{date}", "Read one day",
		"What was planned, done, finished, written and photographed on it."),
		func(ctx context.Context, in *struct {
			Date domain.Date `path:"date" doc:"YYYY-MM-DD"`
			TZ   string      `query:"tz" doc:"IANA time zone the day is in. Defaults to the time_zone setting."`
		}) (*out[*service.Day], error) {
			res, err := s.svc.GetDay(ctx, in.Date, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listTasks", "GET /api/v1/tasks", "List tasks in the order to do them",
		"Open ones by due date, time and priority; completed ones with the latest first."),
		func(ctx context.Context, in *struct {
			Done   bool            `query:"done" doc:"List the completed tasks, not the open ones."`
			When   domain.TaskWhen `query:"when" doc:"Only the overdue ones, with the last due first; the ones due today or later; or the ones without a date. Defaults to all."`
			TZ     string          `query:"tz" doc:"IANA time zone today is in. Defaults to the time_zone setting."`
			Limit  int             `query:"limit" doc:"Defaults to 100, at most 500."`
			Offset int             `query:"offset"`
		}) (*out[*service.TasksPage], error) {
			res, err := s.svc.ListTasks(ctx, service.TasksQuery{Done: in.Done, When: in.When, TimeZone: in.TZ, Limit: in.Limit, Offset: in.Offset})
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("completeTask", "POST /api/v1/tasks/{id}/complete", "Complete a task, or reopen it", "A repeating task moves on to its next date instead."),
		func(ctx context.Context, in *completionByID) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.CompleteTask(ctx, id, in.Body.Done, in.Body.DueDate)
			})
		})

	huma.Register(s.api, op("rescheduleTasks", "POST /api/v1/tasks/reschedule", "Move tasks to other days",
		"Their times and repeats stay. Either all of them move or none, and the ones that are gone are left out of the answer."),
		func(ctx context.Context, in *struct {
			Body struct {
				Tasks []service.DueChange `json:"tasks" doc:"At most 1000."`
			}
		}) (*out[[]*domain.Entity], error) {
			res, err := s.svc.RescheduleTasks(ctx, in.Body.Tasks)
			return answer(ctx, s, res, err)
		})
}
