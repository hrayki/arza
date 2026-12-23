package httpapi

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func (s *Server) registerMusic() {
	huma.Register(s.api, op("getMusic", "GET /api/v1/music", "Read what is in the music library: its albums, artists and playlists",
		"A song is a track whose file is in the Music folder or a folder inside it."), read(s, s.svc.GetMusic))

	huma.Register(s.api, op("listSongs", "GET /api/v1/music/songs", "List songs",
		"A playlist's songs come in its order, an album's by disc and track, all others by artist and album unless you say."),
		func(ctx context.Context, in *struct {
			AlbumID    string          `query:"album_id"`
			ArtistID   string          `query:"artist_id"`
			PlaylistID string          `query:"playlist_id"`
			Singles    bool            `query:"singles" doc:"Only songs that have no album."`
			IDs        []string        `query:"ids" doc:"Only these, in this order; those that don't exist are left out."`
			Sort       domain.SongSort `query:"sort" doc:"For what isn't a playlist or an album. Defaults to artist."`
			Limit      int             `query:"limit" doc:"Defaults to 100, at most 500."`
			Offset     int             `query:"offset"`
		}) (*out[*service.SongsPage], error) {
			query := service.SongsQuery{Singles: in.Singles, Sort: in.Sort, Limit: in.Limit, Offset: in.Offset}
			var err error
			if query.AlbumID, err = domain.ParseOptionalID("album_id", in.AlbumID); err != nil {
				return nil, s.refuse(ctx, err)
			}
			if query.ArtistID, err = domain.ParseOptionalID("artist_id", in.ArtistID); err != nil {
				return nil, s.refuse(ctx, err)
			}
			if query.PlaylistID, err = domain.ParseOptionalID("playlist_id", in.PlaylistID); err != nil {
				return nil, s.refuse(ctx, err)
			}
			if len(in.IDs) > 0 {
				if query.IDs, err = domain.ParseIDs("ids", in.IDs); err != nil {
					return nil, s.refuse(ctx, err)
				}
			}
			res, err := s.svc.ListSongs(ctx, query)
			return answer(ctx, s, res, err)
		})

	huma.Register(s.api, op("setPlaylistTracks", "PUT /api/v1/playlists/{id}/tracks", "Set a playlist's tracks and their order"),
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

	huma.Register(s.api, op("recordListen", "POST /api/v1/music/listens", "Record that a track was played"),
		func(ctx context.Context, in *struct {
			Body struct {
				ID        string    `json:"id,omitempty" doc:"Chosen by the client, so that sending the same play again changes nothing."`
				TrackID   string    `json:"track_id"`
				DurationS float64   `json:"duration_s,omitempty"`
				PlayedAt  time.Time `json:"played_at,omitzero" doc:"When it was played, for a play that is sent later. Defaults to now, and a time in the future counts as now."`
			}
		}) (*nothing, error) {
			track, err := domain.ParseID("track_id", in.Body.TrackID)
			if err != nil {
				return nil, s.refuse(ctx, err)
			}
			var id uuid.UUID
			if in.Body.ID != "" {
				if id, err = domain.ParseID("id", in.Body.ID); err != nil {
					return nil, s.refuse(ctx, err)
				}
			}
			return done(ctx, s, s.svc.RecordListen(ctx, service.Listen{ID: id, TrackID: track, PlayedAt: in.Body.PlayedAt, Seconds: in.Body.DurationS}))
		})

	huma.Register(s.api, op("getMusicStats", "GET /api/v1/music/stats", "Read what was played lately"),
		func(ctx context.Context, in *struct {
			Days int `query:"days"`
		}) (*out[*service.MusicStatsSummary], error) {
			res, err := s.svc.MusicStats(ctx, in.Days)
			return answer(ctx, s, res, err)
		})
}
