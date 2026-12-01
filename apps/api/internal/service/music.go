package service

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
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
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if err := s.checkLockedForAI(ctx, p, &trackID); err != nil {
		return err
	}
	e, err := s.store.Q().GetEntity(ctx, trackID, false)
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
	if err := s.store.Q().InsertListen(ctx, trackID, durationS); err != nil {
		return err
	}
	s.publish("music_listen", trackID, nil, "created")
	return nil
}

func (s *Service) MusicStats(ctx context.Context, days int) (*MusicStatsSummary, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	var since *time.Time
	if days > 0 {
		t := time.Now().UTC().AddDate(0, 0, -days)
		since = &t
	}
	counts, err := s.store.Q().MusicListenCounts(ctx, since, p.IsAI())
	if err != nil {
		return nil, err
	}
	recentRows, err := s.store.Q().RecentListens(ctx, since, p.IsAI(), 20)
	if err != nil {
		return nil, err
	}
	tracks, err := s.store.Q().AllOfTypes(ctx, p.IsAI(), "track")
	if err != nil {
		return nil, err
	}
	artists, err := s.store.Q().AllOfTypes(ctx, p.IsAI(), "artist")
	if err != nil {
		return nil, err
	}
	albums, err := s.store.Q().AllOfTypes(ctx, p.IsAI(), "album")
	if err != nil {
		return nil, err
	}

	trackByID := make(map[uuid.UUID]domain.EntitySummary, len(tracks))
	for _, t := range tracks {
		trackByID[t.ID] = t
	}
	artistByID := make(map[string]string, len(artists))
	for _, a := range artists {
		artistByID[a.ID.String()] = a.Title
	}
	albumByID := make(map[string]string, len(albums))
	for _, a := range albums {
		albumByID[a.ID.String()] = a.Title
	}

	out := &MusicStatsSummary{
		Days:        days,
		TrackCounts: map[string]int{},
		TopTracks:   []TrackListenStat{},
		TopArtists:  []ArtistListenStat{},
		Recent:      []RecentListen{},
	}
	artistPlays := map[string]*ArtistListenStat{}
	for _, c := range counts {
		tr, ok := trackByID[c.TrackID]
		if !ok {
			continue
		}
		out.TotalPlays += c.Plays
		out.TotalSeconds += c.Seconds
		out.UniqueTracks++
		out.TrackCounts[c.TrackID.String()] = c.Plays

		artistID, _ := tr.Properties["artist"].(string)
		artistName := artistByID[artistID]
		albumID, _ := tr.Properties["album"].(string)
		albumName := albumByID[albumID]

		if len(out.TopTracks) < 20 {
			out.TopTracks = append(out.TopTracks, TrackListenStat{
				TrackID:    c.TrackID,
				Title:      tr.Title,
				Artist:     artistName,
				Album:      albumName,
				Plays:      c.Plays,
				Seconds:    c.Seconds,
				LastPlayed: c.LastPlayed,
			})
		}
		if artistName != "" {
			st := artistPlays[artistID]
			if st == nil {
				st = &ArtistListenStat{ArtistID: artistID, Name: artistName}
				artistPlays[artistID] = st
			}
			st.Plays += c.Plays
		}
	}
	for _, st := range artistPlays {
		out.TopArtists = append(out.TopArtists, *st)
	}
	sort.Slice(out.TopArtists, func(i, j int) bool {
		if out.TopArtists[i].Plays != out.TopArtists[j].Plays {
			return out.TopArtists[i].Plays > out.TopArtists[j].Plays
		}
		return out.TopArtists[i].Name < out.TopArtists[j].Name
	})
	if len(out.TopArtists) > 15 {
		out.TopArtists = out.TopArtists[:15]
	}
	for _, r := range recentRows {
		tr, ok := trackByID[r.TrackID]
		if !ok {
			continue
		}
		artistID, _ := tr.Properties["artist"].(string)
		out.Recent = append(out.Recent, RecentListen{
			TrackID:  r.TrackID,
			Title:    tr.Title,
			Artist:   artistByID[artistID],
			PlayedAt: r.PlayedAt,
		})
	}
	return out, nil
}
