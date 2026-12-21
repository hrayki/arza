package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerPhotos() {
	huma.Register(s.api, huma.Operation{OperationID: "listPhotos", Method: http.MethodGet, Path: "/api/v1/photos"},
		func(ctx context.Context, in *struct {
			AlbumID   string `query:"album_id"`
			Loose     bool   `query:"loose"`
			Favourite bool   `query:"favourite"`
			Year      int    `query:"year"`
			Cursor    string `query:"cursor"`
			Limit     int    `query:"limit"`
		}) (*out[*service.PhotosPage], error) {
			aid, err := domain.ParseOptionalID("album_id", in.AlbumID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.ListPhotos(ctx, service.PhotosQuery{
				AlbumID: aid, Loose: in.Loose, Favourite: in.Favourite, Year: in.Year, Cursor: in.Cursor, Limit: in.Limit,
			})
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "photosOnThisDay", Method: http.MethodGet, Path: "/api/v1/photos/on-this-day"},
		func(ctx context.Context, in *struct {
			TZ string `query:"tz"`
		}) (*out[[]service.PhotoItem], error) {
			res, err := s.svc.PhotosOnThisDay(ctx, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "listPhotoDuplicates", Method: http.MethodGet, Path: "/api/v1/photos/duplicates"}, read(s, s.svc.ListPhotoDuplicates))

	huma.Register(s.api, huma.Operation{OperationID: "rotatePhoto", Method: http.MethodPost, Path: "/api/v1/photos/{id}/rotate"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Degrees int `json:"degrees"`
			}
		}) (*out[*service.PhotoItem], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*service.PhotoItem, error) {
				return s.svc.RotatePhoto(ctx, id, in.Body.Degrees)
			})
		})
}
