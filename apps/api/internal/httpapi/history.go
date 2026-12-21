package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (s *Server) registerHistory() {
	huma.Register(s.api, huma.Operation{OperationID: "listActivity", Method: http.MethodGet, Path: "/api/v1/activity"},
		func(ctx context.Context, in *struct {
			EntityID string `query:"entity_id"`
			Action   string `query:"action" enum:"created,updated,deleted" doc:"Only changes of this kind that haven't been undone."`
			Limit    int    `query:"limit"`
			Offset   int    `query:"offset"`
		}) (*struct{ Body []domain.Activity }, error) {
			eid, err := domain.ParseOptionalID("entity_id", in.EntityID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListActivity(ctx, eid, in.Action, in.Limit, in.Offset)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.Activity }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "undoActivity", Method: http.MethodPost, Path: "/api/v1/activity/{id}/undo"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.UndoActivity(ctx, id))
		})

	huma.Register(s.api, huma.Operation{OperationID: "listTrash", Method: http.MethodGet, Path: "/api/v1/trash"},
		func(ctx context.Context, in *struct {
			Type   string `query:"type"`
			Limit  int    `query:"limit"`
			Offset int    `query:"offset"`
		}) (*struct{ Body []domain.EntitySummary }, error) {
			var types []string
			if in.Type != "" {
				for _, t := range strings.Split(in.Type, ",") {
					if v := strings.TrimSpace(t); v != "" {
						types = append(types, v)
					}
				}
			}
			res, err := s.svc.ListTrash(ctx, types, in.Limit, in.Offset)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.EntitySummary }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "restoreTrash", Method: http.MethodPost, Path: "/api/v1/trash/{id}/restore"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.RestoreEntity(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})
}
