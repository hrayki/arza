package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerSeries() {
	huma.Register(s.api, huma.Operation{OperationID: "listSeries", Method: http.MethodGet, Path: "/api/v1/series"},
		func(ctx context.Context, in *struct {
			Kind string `query:"kind"`
		}) (*out[[]service.SeriesView], error) {
			res, err := s.svc.ListSeries(ctx, in.Kind)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "getSeries", Method: http.MethodGet, Path: "/api/v1/series/{id}"}, readOne(s, s.svc.GetSeries))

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
		}) (*out[*service.SeriesDetail], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*service.SeriesDetail, error) {
				entries := make([]service.SeriesEntryInput, 0, len(in.Body.Items))
				for _, it := range in.Body.Items {
					member, err := domain.ParseID("items", it.ID)
					if err != nil {
						return nil, err
					}
					entries = append(entries, service.SeriesEntryInput{ID: member, Position: it.Position, Label: it.Label})
				}
				return s.svc.SetSeriesItems(ctx, id, entries)
			})
		})

	huma.Register(s.api, huma.Operation{OperationID: "entitySeries", Method: http.MethodGet, Path: "/api/v1/entities/{id}/series"}, readOne(s, s.svc.EntitySeries))
}
