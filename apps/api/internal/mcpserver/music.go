package mcpserver

import (
	"context"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerMusic(s *mcp.Server, svc *service.Service) {
	type setPlaylistIn struct {
		ID       string   `json:"id" jsonschema:"Playlist UUID"`
		TrackIDs []string `json:"track_ids" jsonschema:"Ordered list of track UUIDs to place in the playlist"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "set_playlist",
		Description: "Set the ordered list of tracks in a music playlist.",
		Annotations: replaces,
	}, func(ctx context.Context, in setPlaylistIn) (any, error) {
		pid, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		tids, err := domain.ParseIDs("track_ids", in.TrackIDs)
		if err != nil {
			return nil, err
		}
		if err := svc.SetPlaylistTracks(ctx, pid, tids); err != nil {
			return nil, err
		}
		kept := map[uuid.UUID]bool{}
		for _, id := range tids {
			kept[id] = true
		}
		out := map[string]any{"playlist_id": pid, "tracks": len(kept)}
		if len(kept) < len(tids) {
			out["note"] = "a track given more than once is kept once, at its last place"
		}
		return out, nil
	})

	type musicStatsIn struct {
		Days int `json:"days,omitempty" jsonschema:"Optional trailing day window (e.g. 30 or 365; omit or 0 for all time)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "music_stats",
		Description: "Get music listening stats: total plays, listening time, top tracks, top artists, and recent plays.",
		Annotations: reads,
	}, func(ctx context.Context, in musicStatsIn) (any, error) {
		res, err := svc.MusicStats(ctx, in.Days)
		if err != nil {
			return nil, err
		}
		return res, nil
	})
}
