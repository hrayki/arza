package httpapi

import (
	"context"
	"net/http"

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
		Done    bool   `json:"done"`
		DueDate string `json:"due_date,omitempty" doc:"The due date being completed. When a repeating task has already moved on from it, nothing changes."`
	}
}

func (s *Server) registerSchedule() {
	huma.Register(s.api, huma.Operation{OperationID: "listSchedule", Method: http.MethodGet, Path: "/api/v1/schedule"},
		func(ctx context.Context, in *struct {
			From string `query:"from"`
			To   string `query:"to"`
			TZ   string `query:"tz" doc:"IANA time zone the days are in. Defaults to the time_zone setting."`
		}) (*out[[]service.ScheduleItem], error) {
			res, err := s.svc.ListSchedule(ctx, in.From, in.To, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "completeTask", Method: http.MethodPost, Path: "/api/v1/tasks/{id}/complete"},
		func(ctx context.Context, in *completionByID) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.CompleteTask(ctx, id, in.Body.Done, in.Body.DueDate)
			})
		})
}
