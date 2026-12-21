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
	mcp.AddTool(s, &mcp.Tool{
		Name:        "set_playlist",
		Description: "Set the ordered list of tracks in a music playlist.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setPlaylistIn) (*mcp.CallToolResult, any, error) {
		pid, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		tids := make([]uuid.UUID, 0, len(in.TrackIDs))
		for _, raw := range in.TrackIDs {
			tid, err := domain.ParseID("track_ids", raw)
			if err != nil {
				return nil, nil, err
			}
			tids = append(tids, tid)
		}
		if err := svc.SetPlaylistTracks(ctx, pid, tids); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"playlist_id": pid, "tracks": len(tids)}), nil, nil
	})

	type musicStatsIn struct {
		Days int `json:"days,omitempty" jsonschema:"Optional trailing day window (e.g. 30 or 365; omit or 0 for all time)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "music_stats",
		Description: "Get music listening stats: total plays, listening time, top tracks, top artists, and recent plays.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in musicStatsIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.MusicStats(ctx, in.Days)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})
}
