package httpapi

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type PhotosChosen struct {
	AlbumID   string `query:"album_id" doc:"Only photos in this folder."`
	Loose     bool   `query:"loose" doc:"Only photos that aren't in an album."`
	Favourite bool   `query:"favourite" doc:"Only starred photos."`
}

func (s *Server) registerPhotos() {
	huma.Register(s.api, op("listPhotos", "GET /api/v1/photos", "List photos by the day they were taken"),
		func(ctx context.Context, in *struct {
			AlbumID   string `query:"album_id" doc:"Only photos in this folder."`
			Loose     bool   `query:"loose" doc:"Only photos that aren't in an album."`
			Favourite bool   `query:"favourite" doc:"Only starred photos."`
			Year      int    `query:"year" doc:"Only photos taken in this year."`
			Cursor    string `query:"cursor" doc:"The next_cursor of the page before."`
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

	query := func(in PhotosChosen) (service.PhotosQuery, error) {
		album, err := domain.ParseOptionalID("album_id", in.AlbumID)
		return service.PhotosQuery{AlbumID: album, Loose: in.Loose, Favourite: in.Favourite}, err
	}

	huma.Register(s.api, op("listPhotoMonths", "GET /api/v1/photos/months", "Count the photos of each month", "The newest month first, in the time_zone setting. Read a month's photos with listPhotosOfMonth."),
		func(ctx context.Context, in *struct{ PhotosChosen }) (*out[[]service.PhotoMonth], error) {
			of, err := query(in.PhotosChosen)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.PhotoMonths(ctx, of)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listPhotosOfMonth", "GET /api/v1/photos/months/{month}", "List every photo of a month, the newest first"),
		func(ctx context.Context, in *struct {
			Month string `path:"month" doc:"Like 2026-05."`
			PhotosChosen
		}) (*out[[]service.PhotoItem], error) {
			of, err := query(in.PhotosChosen)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			res, err := s.svc.PhotosOfMonth(ctx, in.Month, of)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listPhotosOnThisDay", "GET /api/v1/photos/on-this-day", "List photos taken on this day in other years"),
		func(ctx context.Context, in *struct {
			TZ string `query:"tz" doc:"IANA time zone today is in. Defaults to the time_zone setting. The day a photo was taken is always in that setting."`
		}) (*out[[]service.PhotoItem], error) {
			res, err := s.svc.PhotosOnThisDay(ctx, in.TZ)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("listPhotoDuplicates", "GET /api/v1/photos/duplicates", "List groups of photos that look the same"), read(s, s.svc.ListPhotoDuplicates))

	huma.Register(s.api, op("rotatePhoto", "POST /api/v1/photos/{id}/rotate", "Turn a photo"),
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				Degrees int `json:"degrees" doc:"Clockwise: 90, 180 or 270."`
			}
		}) (*out[*service.PhotoItem], error) {
			return withID(ctx, s, in.ID, func(ctx context.Context, id uuid.UUID) (*service.PhotoItem, error) {
				return s.svc.RotatePhoto(ctx, id, in.Body.Degrees)
			})
		})
}
