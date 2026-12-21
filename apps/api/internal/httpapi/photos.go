package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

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
		}) (*struct{ Body *service.PhotosPage }, error) {
			aid, err := domain.ParseOptionalID("album_id", in.AlbumID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.ListPhotos(ctx, service.PhotosQuery{
				AlbumID: aid, Loose: in.Loose, Favourite: in.Favourite, Year: in.Year, Cursor: in.Cursor, Limit: in.Limit,
			})
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.PhotosPage }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "photosOnThisDay", Method: http.MethodGet, Path: "/api/v1/photos/on-this-day"},
		func(ctx context.Context, in *struct {
			TZ string `query:"tz"`
		}) (*struct{ Body []service.PhotoItem }, error) {
			res, err := s.svc.PhotosOnThisDay(ctx, in.TZ)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.PhotoItem }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "listPhotoDuplicates", Method: http.MethodGet, Path: "/api/v1/photos/duplicates"},
		func(ctx context.Context, _ *struct{}) (*struct{ Body []service.PhotoDuplicateGroup }, error) {
			res, err := s.svc.ListPhotoDuplicates(ctx)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body []service.PhotoDuplicateGroup }{Body: res}, nil
		})

	huma.Register(s.api, huma.Operation{OperationID: "rotatePhoto", Method: http.MethodPost, Path: "/api/v1/photos/{id}/rotate"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Degrees int `json:"degrees"`
			}
		}) (*struct{ Body *service.PhotoItem }, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			res, err := s.svc.RotatePhoto(ctx, id, in.Body.Degrees)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.PhotoItem }{Body: res}, nil
		})
}
