package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerMusic() {
	huma.Register(s.api, huma.Operation{OperationID: "setPlaylistTracks", Method: http.MethodPut, Path: "/api/v1/playlists/{id}/tracks"},
		func(ctx context.Context, in *struct {
			ID   string `path:"id"`
			Body struct {
				TrackIDs []string `json:"track_ids"`
			}
		}) (*nothing, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			tracks, err := domain.ParseIDs("track_ids", in.Body.TrackIDs)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			return done(ctx, s, s.svc.SetPlaylistTracks(ctx, id, tracks))
		})

	huma.Register(s.api, huma.Operation{OperationID: "recordMusicListen", Method: http.MethodPost, Path: "/api/v1/music/listens"},
		func(ctx context.Context, in *struct {
			Body struct {
				TrackID   string  `json:"track_id"`
				DurationS float64 `json:"duration_s,omitempty"`
			}
		}) (*nothing, error) {
			track, err := domain.ParseID("track_id", in.Body.TrackID)
			if err == nil {
				err = s.svc.RecordListen(ctx, track, in.Body.DurationS)
			}
			return done(ctx, s, err)
		})

	huma.Register(s.api, huma.Operation{OperationID: "musicStats", Method: http.MethodGet, Path: "/api/v1/music/stats"},
		func(ctx context.Context, in *struct {
			Days int `query:"days"`
		}) (*out[*service.MusicStatsSummary], error) {
			res, err := s.svc.MusicStats(ctx, in.Days)
			return answer(ctx, s, res, err)
		})
}
