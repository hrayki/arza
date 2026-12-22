package httpapi

import (
	"context"
	"net/http"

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
		}) (*out[[]domain.Activity], error) {
			eid, err := domain.ParseOptionalID("entity_id", in.EntityID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListActivity(ctx, eid, in.Action, in.Limit, in.Offset)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "undoActivity", Method: http.MethodPost, Path: "/api/v1/activity/{id}/undo"}, changeOne(s, s.svc.UndoActivity))

	huma.Register(s.api, huma.Operation{OperationID: "listTrash", Method: http.MethodGet, Path: "/api/v1/trash"},
		func(ctx context.Context, in *struct {
			Type   string `query:"type"`
			Limit  int    `query:"limit"`
			Offset int    `query:"offset"`
		}) (*out[[]domain.EntitySummary], error) {
			res, err := s.svc.ListTrash(ctx, commaList(in.Type), in.Limit, in.Offset)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "restoreTrash", Method: http.MethodPost, Path: "/api/v1/trash/{id}/restore"}, readOne(s, s.svc.RestoreEntity))
}
