package service

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type TrackListenStat struct {
	TrackID    uuid.UUID `json:"track_id"`
	Title      string    `json:"title"`
	Artist     string    `json:"artist,omitempty"`
	Album      string    `json:"album,omitempty"`
	Plays      int       `json:"plays"`
	Seconds    float64   `json:"seconds"`
	LastPlayed time.Time `json:"last_played"`
}

type ArtistListenStat struct {
	ArtistID string `json:"artist_id,omitempty"`
	Name     string `json:"name"`
	Plays    int    `json:"plays"`
}

type RecentListen struct {
	TrackID  uuid.UUID `json:"track_id"`
	Title    string    `json:"title"`
	Artist   string    `json:"artist,omitempty"`
	PlayedAt time.Time `json:"played_at"`
}

type MusicStatsSummary struct {
	Days         int                `json:"days"`
	TotalPlays   int                `json:"total_plays"`
	TotalSeconds float64            `json:"total_seconds"`
	UniqueTracks int                `json:"unique_tracks"`
	TrackCounts  map[string]int     `json:"track_counts"`
	TopTracks    []TrackListenStat  `json:"top_tracks"`
	TopArtists   []ArtistListenStat `json:"top_artists"`
	Recent       []RecentListen     `json:"recent"`
}

func (s *Service) RecordListen(ctx context.Context, trackID uuid.UUID, durationS float64) error {
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		e, err := tx.GetEntity(ctx, trackID, false)
		if err != nil {
			return err
		}
		if e.Type != "track" {
			return domain.Invalid("track_id", "not a track")
		}
		if durationS <= 0 {
			if d, ok := e.Properties["duration"].(float64); ok && d > 0 {
				durationS = d
			}
		}
		return tx.InsertListen(ctx, trackID, durationS)
	})
	if err != nil {
		return err
	}
	s.publish("music_listen", trackID, nil, "created")
	return nil
}

func (s *Service) MusicStats(ctx context.Context, days int) (*MusicStatsSummary, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if days < 0 {
		return nil, domain.Invalid("days", "days can't be negative")
	}
	var since time.Time
	if days > 0 {
		since = time.Now().AddDate(0, 0, -days)
	}
	counts, err := view.MusicListenCounts(ctx, since)
	if err != nil {
		return nil, err
	}
	recent, err := view.RecentListens(ctx, since, recentShown)
	if err != nil {
		return nil, err
	}
	out := &MusicStatsSummary{
		Days: days, UniqueTracks: len(counts), TrackCounts: make(map[string]int, len(counts)),
		TopTracks: []TrackListenStat{}, TopArtists: []ArtistListenStat{}, Recent: []RecentListen{},
	}
	byArtist := map[uuid.UUID]int{}
	for _, c := range counts {
		out.TotalPlays += c.Plays
		out.TotalSeconds += c.Seconds
		out.TrackCounts[c.TrackID.String()] = c.Plays
		if c.ArtistID != nil {
			byArtist[*c.ArtistID] += c.Plays
		}
	}
	shown := counts[:min(len(counts), topTracks)]
	var ids []uuid.UUID
	for _, c := range shown {
		ids = append(ids, c.TrackID)
	}
	for _, l := range recent {
		ids = append(ids, l.TrackID)
	}
	tracks, err := view.SummariesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	named := slices.Collect(maps.Keys(byArtist))
	for _, t := range tracks {
		for _, field := range []string{"artist", "album"} {
			if id, err := uuid.Parse(metaString(t.Properties, field)); err == nil {
				named = append(named, id)
			}
		}
	}
	titles, err := view.TitlesOf(ctx, named)
	if err != nil {
		return nil, err
	}
	title := func(t domain.EntitySummary, field string) string {
		id, _ := uuid.Parse(metaString(t.Properties, field))
		return titles[id]
	}
	for _, c := range shown {
		t := tracks[c.TrackID]
		out.TopTracks = append(out.TopTracks, TrackListenStat{
			TrackID: c.TrackID, Title: t.Title, Artist: title(t, "artist"), Album: title(t, "album"),
			Plays: c.Plays, Seconds: c.Seconds, LastPlayed: c.LastPlayed,
		})
	}
	for id, plays := range byArtist {
		if name := titles[id]; name != "" {
			out.TopArtists = append(out.TopArtists, ArtistListenStat{ArtistID: id.String(), Name: name, Plays: plays})
		}
	}
	slices.SortFunc(out.TopArtists, func(a, b ArtistListenStat) int {
		return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(a.Name, b.Name))
	})
	out.TopArtists = out.TopArtists[:min(len(out.TopArtists), topArtists)]
	for _, l := range recent {
		t := tracks[l.TrackID]
		out.Recent = append(out.Recent, RecentListen{TrackID: l.TrackID, Title: t.Title, Artist: title(t, "artist"), PlayedAt: l.PlayedAt})
	}
	return out, nil
}

const (
	topTracks   = 20
	topArtists  = 15
	recentShown = 20
)
