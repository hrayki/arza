package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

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
		}) (*struct{}, error) {
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, mapErr(err)
			}
			var tids []uuid.UUID
			for _, raw := range in.Body.TrackIDs {
				tid, err := domain.ParseID("track_ids", raw)
				if err != nil {
					return nil, mapErr(err)
				}
				tids = append(tids, tid)
			}
			return &struct{}{}, mapErr(s.svc.SetPlaylistTracks(ctx, id, tids))
		})

	huma.Register(s.api, huma.Operation{OperationID: "recordMusicListen", Method: http.MethodPost, Path: "/api/v1/music/listens"},
		func(ctx context.Context, in *struct {
			Body struct {
				TrackID   string  `json:"track_id"`
				DurationS float64 `json:"duration_s,omitempty"`
			}
		}) (*struct{}, error) {
			tid, err := domain.ParseID("track_id", in.Body.TrackID)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{}{}, mapErr(s.svc.RecordListen(ctx, tid, in.Body.DurationS))
		})

	huma.Register(s.api, huma.Operation{OperationID: "musicStats", Method: http.MethodGet, Path: "/api/v1/music/stats"},
		func(ctx context.Context, in *struct {
			Days int `query:"days"`
		}) (*struct{ Body *service.MusicStatsSummary }, error) {
			res, err := s.svc.MusicStats(ctx, in.Days)
			if err != nil {
				return nil, mapErr(err)
			}
			return &struct{ Body *service.MusicStatsSummary }{Body: res}, nil
		})
}
