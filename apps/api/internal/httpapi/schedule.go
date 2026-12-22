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
		DueDate domain.Date `json:"due_date,omitempty" doc:"The due date being completed. When a repeating task has already moved on from it, nothing changes."`
	}
}

func (s *Server) registerSchedule() {
	huma.Register(s.api, op("listSchedule", "GET /api/v1/schedule", "List events and tasks between two days", "Repeating events are listed once for each day they fall on."),
		func(ctx context.Context, in *struct {
			From string `query:"from" doc:"The first day, YYYY-MM-DD. Defaults to a week ago."`
			To   string `query:"to" doc:"The last day, YYYY-MM-DD. Defaults to five weeks ahead."`
			TZ   string `query:"tz" doc:"IANA time zone the days are in. Defaults to the time_zone setting."`
		}) (*out[[]service.ScheduleItem], error) {
			res, err := s.svc.ListSchedule(ctx, in.From, in.To, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listTasks", "GET /api/v1/tasks", "List tasks in the order to do them",
		"Open ones by due date, time and priority; completed ones with the latest first."),
		func(ctx context.Context, in *struct {
			Done   bool `query:"done" doc:"List the completed tasks, not the open ones."`
			Limit  int  `query:"limit" doc:"Defaults to 100, at most 500."`
			Offset int  `query:"offset"`
		}) (*out[*service.TasksPage], error) {
			res, err := s.svc.ListTasks(ctx, in.Done, in.Limit, in.Offset)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("completeTask", "POST /api/v1/tasks/{id}/complete", "Complete a task, or reopen it", "A repeating task moves on to its next date instead."),
		func(ctx context.Context, in *completionByID) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.CompleteTask(ctx, id, in.Body.Done, in.Body.DueDate)
			})
		})
}
