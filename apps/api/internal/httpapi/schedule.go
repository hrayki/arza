package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerSchedule() {
	huma.Register(s.api, huma.Operation{OperationID: "listSchedule", Method: http.MethodGet, Path: "/api/v1/schedule"},
		func(ctx context.Context, in *struct {
			From string `query:"from"`
			To   string `query:"to"`
			TZ   string `query:"tz" doc:"IANA time zone the days are in. Defaults to the time_zone setting."`
		}) (*struct{ Body []service.ScheduleItem }, error) {
			res, err := s.svc.ListSchedule(ctx, in.From, in.To, in.TZ)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.ScheduleItem }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "completeTask", Method: http.MethodPost, Path: "/api/v1/tasks/{id}/complete"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Done bool `json:"done"`
			}
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.CompleteTask(ctx, id, in.Body.Done)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})
}
