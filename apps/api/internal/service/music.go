package service

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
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
	TopTracks    []TrackListenStat  `json:"top_tracks"`
	TopArtists   []ArtistListenStat `json:"top_artists"`
	Recent       []RecentListen     `json:"recent"`
}

type Listen = store.Listen

func (s *Service) RecordListen(ctx context.Context, l Listen) error {
	if l.ID == uuid.Nil {
		l.ID = domain.NewID()
	}
	if now := time.Now(); l.PlayedAt.IsZero() || l.PlayedAt.After(now) {
		l.PlayedAt = now
	}
	var added bool
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		e, err := tx.GetEntity(ctx, l.TrackID, false)
		if err != nil {
			return err
		}
		if e.Type != domain.TypeTrack {
			return domain.Invalid("track_id", "not a track")
		}
		if l.Seconds <= 0 {
			l.Seconds = domain.Read[domain.TrackProperties](e.Properties).Duration
		}
		added, err = tx.InsertListen(ctx, l)
		return err
	})
	if err != nil {
		return err
	}
	if added {
		s.announce(live.Listens, l.TrackID, nil, live.Created)
	}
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
		Days: days, UniqueTracks: len(counts),
		TopTracks: []TrackListenStat{}, TopArtists: []ArtistListenStat{}, Recent: []RecentListen{},
	}
	byArtist := map[uuid.UUID]int{}
	for _, c := range counts {
		out.TotalPlays += c.Plays
		out.TotalSeconds += c.Seconds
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
		track := domain.Read[domain.TrackProperties](t.Properties)
		for _, ref := range []domain.Ref{track.Artist, track.Album} {
			if id, err := uuid.Parse(string(ref)); err == nil {
				named = append(named, id)
			}
		}
	}
	titles, err := view.TitlesOf(ctx, named)
	if err != nil {
		return nil, err
	}
	title := func(ref domain.Ref) string {
		id, err := uuid.Parse(string(ref))
		if err != nil {
			return ""
		}
		return titles[id]
	}
	for _, c := range shown {
		t := tracks[c.TrackID]
		track := domain.Read[domain.TrackProperties](t.Properties)
		out.TopTracks = append(out.TopTracks, TrackListenStat{
			TrackID: c.TrackID, Title: t.Title, Artist: title(track.Artist), Album: title(track.Album),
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
		out.Recent = append(out.Recent, RecentListen{TrackID: l.TrackID, Title: t.Title, Artist: title(domain.Read[domain.TrackProperties](t.Properties).Artist), PlayedAt: l.PlayedAt})
	}
	return out, nil
}

const (
	topTracks   = 20
	topArtists  = 15
	recentShown = 20
)

func (s *Service) SetPlaylistTracks(ctx context.Context, playlistID uuid.UUID, trackIDs []uuid.UUID) error {
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		e, err := tx.GetEntity(ctx, playlistID, false)
		if err != nil {
			return err
		}
		if e.Type != domain.TypePlaylist {
			return domain.Invalid("id", "not a playlist")
		}
		members, err := tx.Members(ctx, playlistID, domain.RelationInPlaylist)
		if err != nil {
			return err
		}
		trashed := map[uuid.UUID]bool{}
		for _, m := range members {
			trashed[m.ID] = m.Trashed && !m.Hidden
		}
		var chosen []slot
		for i, id := range trackIDs {
			if trashed[id] {
				continue
			}
			t, err := tx.GetEntity(ctx, id, false)
			if errors.Is(err, domain.ErrNotFound) || (err == nil && t.Type != domain.TypeTrack) {
				return domain.Invalid("track_ids", "%s is not a track", id)
			} else if err != nil {
				return err
			}
			chosen = slices.DeleteFunc(chosen, func(sl slot) bool { return sl.id == id })
			chosen = append(chosen, slot{id: id, title: t.Title, pos: float64(i + 1)})
		}
		return changeMembers(ctx, tx, e, tracksOf, func(old []slot) ([]slot, error) { return arrange(old, chosen, false), nil })
	})
	if err != nil {
		return err
	}
	s.publish(domain.TypePlaylist, playlistID, nil, live.Updated)
	return nil
}
