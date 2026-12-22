package httpapi

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerSeries() {
	huma.Register(s.api, op("listSeries", "GET /api/v1/series", "List series"),
		func(ctx context.Context, in *struct {
			Kind domain.SeriesKind `query:"kind"`
		}) (*out[[]service.SeriesView], error) {
			res, err := s.svc.ListSeries(ctx, in.Kind)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("getSeries", "GET /api/v1/series/{id}", "Read a series and its titles"), readOne(s, s.svc.GetSeries))

	huma.Register(s.api, op("setSeriesItems", "PUT /api/v1/series/{id}/items", "Set a series' titles, their places and their order"),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Items []service.SeriesEntry `json:"items"`
			}
		}) (*out[*service.SeriesView], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*service.SeriesView, error) {
				return s.svc.SetSeriesItems(ctx, id, in.Body.Items)
			})
		})

	huma.Register(s.api, op("listSeriesOf", "GET /api/v1/entities/{id}/series", "List the series a title is in"), readOne(s, s.svc.EntitySeries))
}
