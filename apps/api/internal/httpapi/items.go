package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerItems() {
	huma.Register(s.api, huma.Operation{OperationID: "listTypes", Method: http.MethodGet, Path: "/api/v1/types"},
		read(s, func(context.Context) ([]*domain.EntityType, error) { return domain.Types(), nil }))

	huma.Register(s.api, huma.Operation{OperationID: "listEntities", Method: http.MethodGet, Path: "/api/v1/entities"},
		func(ctx context.Context, in *struct {
			Type     string `query:"type"`
			ParentID string `query:"parent_id"`
			RootOnly bool   `query:"root_only"`
			Kind     string `query:"kind" doc:"Only files of this kind: image, pdf, document, text, video, audio or other."`
			Newest   bool   `query:"newest" doc:"List the newest first, not the last changed."`
			Limit    int    `query:"limit"`
			Offset   int    `query:"offset"`
		}) (*out[[]domain.EntitySummary], error) {
			pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListEntities(ctx, domain.ListFilter{
				Types: commaList(in.Type), ParentID: pid, RootOnly: in.RootOnly, Kind: in.Kind, Newest: in.Newest, Limit: in.Limit, Offset: in.Offset,
			})
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "createEntity", Method: http.MethodPost, Path: "/api/v1/entities", MaxBodyBytes: maxNote, BodyReadTimeout: time.Minute},
		func(ctx context.Context, in *struct{ Body service.CreateEntityInput }) (*out[*domain.Entity], error) {
			e, err := s.svc.CreateEntity(ctx, in.Body)
			return answer(ctx, s, e, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "getEntity", Method: http.MethodGet, Path: "/api/v1/entities/{id}"},
		readOne(s, func(ctx context.Context, id uuid.UUID) (found struct {
			Entity    *domain.Entity    `json:"entity"`
			Relations []domain.Relation `json:"relations"`
		}, err error) {
			if found.Entity, err = s.svc.GetEntity(ctx, id); err != nil {
				return found, err
			}
			found.Relations, err = s.svc.ListRelations(ctx, id)
			return found, err
		}))

	huma.Register(s.api, huma.Operation{OperationID: "updateEntity", Method: http.MethodPatch, Path: "/api/v1/entities/{id}", MaxBodyBytes: maxNote, BodyReadTimeout: time.Minute},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body service.UpdateEntityInput
		}) (*out[*domain.Entity], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
				return s.svc.UpdateEntity(ctx, id, in.Body)
			})
		})

	huma.Register(s.api, huma.Operation{OperationID: "deleteEntity", Method: http.MethodDelete, Path: "/api/v1/entities/{id}"}, changeOne(s, s.svc.DeleteEntity))

	huma.Register(s.api, huma.Operation{OperationID: "search", Method: http.MethodGet, Path: "/api/v1/search"},
		func(ctx context.Context, in *struct {
			Q     string `query:"q"`
			Type  string `query:"type"`
			Limit int    `query:"limit"`
		}) (*out[[]domain.EntitySummary], error) {
			res, err := s.svc.Search(ctx, in.Q, commaList(in.Type), in.Limit)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "linkEntities", Method: http.MethodPost, Path: "/api/v1/relations"},
		func(ctx context.Context, in *struct {
			Body struct {
				SourceID string `json:"source_id"`
				TargetID string `json:"target_id"`
				Type     string `json:"type,omitempty"`
				Label    string `json:"label,omitempty"`
			}
		}) (*nothing, error) {
			source, target, err := linkEnds(in.Body.SourceID, in.Body.TargetID)
			if err == nil {
				err = s.svc.LinkEntities(ctx, source, target, in.Body.Type, in.Body.Label)
			}
			return done(ctx, s, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "unlinkEntities", Method: http.MethodDelete, Path: "/api/v1/relations"},
		func(ctx context.Context, in *struct {
			SourceID string `query:"source_id"`
			TargetID string `query:"target_id"`
			Type     string `query:"type"`
		}) (*nothing, error) {
			source, target, err := linkEnds(in.SourceID, in.TargetID)
			if err == nil {
				_, err = s.svc.UnlinkEntities(ctx, source, target, in.Type)
			}
			return done(ctx, s, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "entityLinks", Method: http.MethodGet, Path: "/api/v1/entities/{id}/links"}, readOne(s, s.svc.EntityLinks))
}

func linkEnds(source, target string) (uuid.UUID, uuid.UUID, error) {
	from, err := domain.ParseID("source_id", source)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	to, err := domain.ParseID("target_id", target)
	return from, to, err
}
