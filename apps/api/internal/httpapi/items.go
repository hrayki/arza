package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Server) registerItems() {
	huma.Register(s.api, huma.Operation{OperationID: "listTypes", Method: http.MethodGet, Path: "/api/v1/types"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []*domain.EntityType }, error) {
			return &struct{ Body []*domain.EntityType }{Body: domain.Types()}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "listEntities", Method: http.MethodGet, Path: "/api/v1/entities"},
		func(ctx context.Context, in *struct {
			Type     string `query:"type"`
			ParentID string `query:"parent_id"`
			RootOnly bool   `query:"root_only"`
			Limit    int    `query:"limit"`
			Offset   int    `query:"offset"`
		}) (*struct{ Body []domain.EntitySummary }, error) {
			var types []string
			if in.Type != "" {
				for _, t := range strings.Split(in.Type, ",") {
					if s := strings.TrimSpace(t); s != "" {
						types = append(types, s)
					}
				}
			}
			pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListEntities(ctx, store.ListFilter{
				Types: types, ParentID: pid, RootOnly: in.RootOnly, Limit: in.Limit, Offset: in.Offset,
			})
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.EntitySummary }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "createEntity", Method: http.MethodPost, Path: "/api/v1/entities"},
		func(ctx context.Context, in *struct{ Body service.CreateEntityInput }) (*struct{ Body *domain.Entity }, error) {
			res, err := s.svc.CreateEntity(ctx, in.Body)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "getEntity", Method: http.MethodGet, Path: "/api/v1/entities/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct {
			Body struct {
				Entity    *domain.Entity    `json:"entity"`
				Relations []domain.Relation `json:"relations"`
			}
		}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.GetEntity(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			rels, err := s.svc.ListRelations(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			out := &struct {
				Body struct {
					Entity    *domain.Entity    `json:"entity"`
					Relations []domain.Relation `json:"relations"`
				}
			}{}
			out.Body.Entity = e
			out.Body.Relations = rels
			return out, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "updateEntity", Method: http.MethodPatch, Path: "/api/v1/entities/{id}"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body service.UpdateEntityInput
		}) (*struct{ Body *domain.Entity }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			e, err := s.svc.UpdateEntity(ctx, id, in.Body)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *domain.Entity }{Body: e}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "deleteEntity", Method: http.MethodDelete, Path: "/api/v1/entities/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.DeleteEntity(ctx, id))
		})

	huma.Register(s.api, huma.Operation{OperationID: "search", Method: http.MethodGet, Path: "/api/v1/search"},
		func(ctx context.Context, in *struct {
			Q     string `query:"q"`
			Type  string `query:"type"`
			Limit int    `query:"limit"`
		}) (*struct{ Body []domain.EntitySummary }, error) {
			var types []string
			if in.Type != "" {
				types = strings.Split(in.Type, ",")
			}
			res, err := s.svc.Search(ctx, in.Q, types, in.Limit)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []domain.EntitySummary }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "linkEntities", Method: http.MethodPost, Path: "/api/v1/relations"},
		func(ctx context.Context, in *struct {
			Body struct {
				SourceID string `json:"source_id"`
				TargetID string `json:"target_id"`
				Type     string `json:"type,omitempty"`
				Label    string `json:"label,omitempty"`
			}
		}) (*struct{}, error) {
			src, err := domain.ParseID("source_id", in.Body.SourceID)
			if err != nil {
				return nil, mapErr(err)
			}
			dst, err := domain.ParseID("target_id", in.Body.TargetID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.LinkEntities(ctx, src, dst, in.Body.Type, in.Body.Label))
		})

	huma.Register(s.api, huma.Operation{OperationID: "unlinkEntities", Method: http.MethodDelete, Path: "/api/v1/relations"},
		func(ctx context.Context, in *struct {
			SourceID string `query:"source_id"`
			TargetID string `query:"target_id"`
			Type     string `query:"type"`
		}) (*struct{}, error) {
			src, err := domain.ParseID("source_id", in.SourceID)
			if err != nil {
				return nil, mapErr(err)
			}
			dst, err := domain.ParseID("target_id", in.TargetID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.UnlinkEntities(ctx, src, dst, in.Type))
		})

	huma.Register(s.api, huma.Operation{OperationID: "entityLinks", Method: http.MethodGet, Path: "/api/v1/entities/{id}/links"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.EntityLinks }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.EntityLinks(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.EntityLinks }{Body: res}, nil
		})
}
