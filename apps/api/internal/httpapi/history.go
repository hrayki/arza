package httpapi

import (
	"context"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (s *Server) registerHistory() {
	huma.Register(s.api, op("listActivity", "GET /api/v1/activity", "List changes", "The latest first."),
		func(ctx context.Context, in *struct {
			EntityID string           `query:"entity_id"`
			Action   domain.Action    `query:"action" doc:"Only changes of this kind that haven't been undone."`
			By       domain.ActorKind `query:"by" doc:"Only what the owner, an AI client or the server did."`
			Limit    int              `query:"limit"`
			Offset   int              `query:"offset"`
		}) (*out[[]domain.Activity], error) {
			eid, err := domain.ParseOptionalID("entity_id", in.EntityID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListActivity(ctx, domain.ActivityFilter{EntityID: eid, Action: in.Action, By: in.By}, in.Limit, in.Offset)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("undoActivity", "POST /api/v1/activity/{id}/undo", "Undo a change"), changeOne(s, s.svc.UndoActivity))

	huma.Register(s.api, op("listTrash", "GET /api/v1/trash", "List deleted items"),
		func(ctx context.Context, in *struct {
			Type   []domain.Type `query:"type"`
			Limit  int           `query:"limit"`
			Offset int           `query:"offset"`
		}) (*out[[]domain.EntitySummary], error) {
			res, err := s.svc.ListTrash(ctx, in.Type, in.Limit, in.Offset)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("restoreEntity", "POST /api/v1/trash/{id}/restore", "Take an item out of the trash", "What was deleted along with it comes back too."), readOne(s, s.svc.RestoreEntity))
}
