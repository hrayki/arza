package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerSeries() {
	huma.Register(s.api, huma.Operation{OperationID: "listSeries", Method: http.MethodGet, Path: "/api/v1/series"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind"`
		}) (*struct{ Body []service.SeriesView }, error) {
			res, err := s.svc.ListSeries(ctx, in.Kind)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.SeriesView }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "getSeries", Method: http.MethodGet, Path: "/api/v1/series/{id}"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body *service.SeriesDetail }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.GetSeries(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.SeriesDetail }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "setSeriesItems", Method: http.MethodPut, Path: "/api/v1/series/{id}/items"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Items []struct {
					ID       string   `json:"id"`
					Position *float64 `json:"position,omitempty"`
					Label    string   `json:"label,omitempty"`
				} `json:"items"`
			}
		}) (*struct{ Body *service.SeriesDetail }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			entries := make([]service.SeriesEntryInput, 0, len(in.Body.Items))
			for _, it := range in.Body.Items {
				tid, err := domain.ParseID("items", it.ID)
				if err != nil {
					return nil, mapErr(err)
				}
				entries = append(entries, service.SeriesEntryInput{
					ID:       tid,
					Position: it.Position,
					Label:    it.Label,
				})
			}
			res, err := s.svc.SetSeriesItems(ctx, id, entries)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.SeriesDetail }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "entitySeries", Method: http.MethodGet, Path: "/api/v1/entities/{id}/series"},
		func(ctx context.Context, in *struct {
			ID string `path:"id"`
		}) (*struct{ Body []service.ItemSeriesContext }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.EntitySeries(ctx, id)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.ItemSeriesContext }{Body: res}, nil
		})
}
