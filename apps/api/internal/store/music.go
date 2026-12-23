package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type TrackListenCount struct {
	TrackID    uuid.UUID
	ArtistID   *uuid.UUID
	Plays      int
	Seconds    float64
	LastPlayed time.Time
}

type RecentListenRow struct {
	TrackID  uuid.UUID
	PlayedAt time.Time
}

func (q *Tx) InsertListen(ctx context.Context, l Listen) (added bool, err error) {
	if err := q.reach(ctx, l.TrackID); err != nil {
		return false, err
	}
	done, err := q.db.ExecContext(ctx,
		`INSERT INTO music_listens (id, track_id, played_at, duration_s) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		l.ID.String(), l.TrackID.String(), domain.Timestamp(l.PlayedAt), max(l.Seconds, 0))
	if err != nil {
		return false, err
	}
	n, err := done.RowsAffected()
	return n > 0, err
}

func (q *Queries) MusicListenCounts(ctx context.Context, since time.Time) ([]TrackListenCount, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT l.track_id, json_extract(e.properties, '$.artist'), l.plays, l.seconds, l.latest
		FROM (SELECT track_id, COUNT(*) AS plays, SUM(duration_s) AS seconds, MAX(played_at) AS latest FROM music_listens WHERE played_at >= ? GROUP BY track_id) l
		JOIN entities e ON e.id = l.track_id WHERE e.deleted_at IS NULL AND `+q.sees("e")+` ORDER BY l.plays DESC, l.latest DESC`, domain.Timestamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrackListenCount{}
	for rows.Next() {
		var c TrackListenCount
		var latest string
		var artist sql.NullString
		if err := rows.Scan(&c.TrackID, &artist, &c.Plays, &c.Seconds, &latest); err != nil {
			return nil, err
		}
		c.ArtistID, c.LastPlayed = parseOptID(artist), parseTime(latest)
		out = append(out, c)
	}
	return out, rows.Err()
}

func (q *Queries) RecentListens(ctx context.Context, since time.Time, limit int) ([]RecentListenRow, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT l.track_id, l.played_at FROM music_listens l JOIN entities e ON e.id = l.track_id
		WHERE l.played_at >= ? AND e.deleted_at IS NULL AND `+q.sees("e")+` ORDER BY l.played_at DESC LIMIT ?`, domain.Timestamp(since), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentListenRow{}
	for rows.Next() {
		var l RecentListenRow
		var played string
		if err := rows.Scan(&l.TrackID, &played); err != nil {
			return nil, err
		}
		l.PlayedAt = parseTime(played)
		out = append(out, l)
	}
	return out, rows.Err()
}

func (q *Queries) AlbumsTitled(ctx context.Context, title string) ([]domain.Album, error) {
	ids, err := q.titled(ctx, domain.TypeAlbum, title)
	if err != nil {
		return nil, err
	}
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	albums, at, err := q.albumsByArtist(ctx, in)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT json_extract(e.properties, '$.album'), COALESCE(f.parent_id, ''),
		COALESCE(json_extract(e.properties, '$.disc_number'), 0), COALESCE(json_extract(e.properties, '$.track_number'), 0),
		COALESCE(json_extract(f.metadata, '$.tags.compilation'), '') = '1'
		FROM entities e JOIN entities f ON f.id = json_extract(e.properties, '$.file')
		WHERE e.type = 'track' AND e.deleted_at IS NULL AND json_extract(e.properties, '$.album') IN (SELECT value FROM json_each(?)) AND `+q.sees("e"), in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var album domain.Ref
		var s domain.Song
		if err := rows.Scan(&album, &s.Folder, &s.Disc, &s.Number, &s.Compilation); err != nil {
			return nil, err
		}
		albums[at[album]].Songs = append(albums[at[album]].Songs, s)
	}
	return albums, rows.Err()
}

func (q *Queries) albumsByArtist(ctx context.Context, ids string) ([]domain.Album, map[domain.Ref]int, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT e.id, COALESCE(a.title, '') FROM json_each(?) asked JOIN entities e ON e.id = asked.value
		LEFT JOIN entities a ON a.id = json_extract(e.properties, '$.artist') AND `+q.sees("a")+`
		WHERE `+q.sees("e")+` ORDER BY asked.key`, ids)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var albums []domain.Album
	at := map[domain.Ref]int{}
	for rows.Next() {
		var a domain.Album
		if err := rows.Scan(&a.ID, &a.Artist); err != nil {
			return nil, nil, err
		}
		at[a.ID] = len(albums)
		albums = append(albums, a)
	}
	return albums, at, rows.Err()
}

type Song struct {
	ID       uuid.UUID
	Title    string
	Artist   *uuid.UUID
	Album    *uuid.UUID
	Track    int
	Disc     int
	Year     int
	Duration float64
	File     uuid.UUID
	Version  int
	Thumb    bool
}

type songFile struct {
	version int
	thumb   bool
}

func (q *Queries) filesUnder(ctx context.Context, folder uuid.UUID) (map[uuid.UUID]songFile, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH RECURSIVE inside(id) AS (
			SELECT ?
			UNION
			SELECT e.id FROM inside i JOIN entities e INDEXED BY idx_entities_parent ON e.parent_id = i.id
			WHERE e.type = 'file_folder' AND e.deleted_at IS NULL
		)
		SELECT e.id, e.version, COALESCE(json_extract(e.metadata, '$.thumb'), '') != ''
		FROM entities e INDEXED BY idx_entities_parent
		WHERE e.parent_id IN (SELECT id FROM inside) AND e.type = 'file' AND e.deleted_at IS NULL AND `+q.sees("e"), folder.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]songFile{}
	for rows.Next() {
		var id uuid.UUID
		var f songFile
		if err := rows.Scan(&id, &f.version, &f.thumb); err != nil {
			return nil, err
		}
		out[id] = f
	}
	return out, rows.Err()
}

func (q *Queries) Songs(ctx context.Context, folder uuid.UUID) ([]Song, error) {
	files, err := q.filesUnder(ctx, folder)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT e.id, e.title, e.properties FROM entities e INDEXED BY idx_entities_type
		WHERE e.type = 'track' AND e.deleted_at IS NULL AND `+q.seesInScan("e"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Song
	for rows.Next() {
		var s Song
		var properties sql.RawBytes
		if err := rows.Scan(&s.ID, &s.Title, &properties); err != nil {
			return nil, err
		}
		var track domain.TrackProperties
		var ofAnotherKind *json.UnmarshalTypeError
		if err := json.Unmarshal(properties, &track); err != nil && !errors.As(err, &ofAnotherKind) {
			return nil, err
		}
		id, ok := refID(string(track.File))
		file, inside := files[id]
		if !ok || !inside {
			continue
		}
		s.File, s.Version, s.Thumb = id, file.version, file.thumb
		s.Track, s.Disc, s.Year, s.Duration = track.TrackNumber, track.DiscNumber, track.Year, track.Duration
		if artist, ok := refID(string(track.Artist)); ok {
			s.Artist = &artist
		}
		if album, ok := refID(string(track.Album)); ok {
			s.Album = &album
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

type PlaylistEntry struct{ Playlist, Track uuid.UUID }

func (q *Queries) PlaylistEntries(ctx context.Context) ([]PlaylistEntry, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT r.source_id, r.target_id FROM relations r JOIN entities e ON e.id = r.source_id
		WHERE r.type = 'in_playlist' AND e.deleted_at IS NULL AND `+q.sees("e")+` ORDER BY COALESCE(r.position, 0), r.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PlaylistEntry
	for rows.Next() {
		var p PlaylistEntry
		if err := rows.Scan(&p.Playlist, &p.Track); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queries) PlaysOf(ctx context.Context, tracks []uuid.UUID) (map[uuid.UUID]int, error) {
	in, err := jsonList(tracks)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT l.track_id, COUNT(*) FROM music_listens l JOIN entities e ON e.id = l.track_id
		WHERE l.track_id IN (SELECT value FROM json_each(?)) AND e.deleted_at IS NULL AND `+q.sees("e")+` GROUP BY l.track_id`, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var plays int
		if err := rows.Scan(&id, &plays); err != nil {
			return nil, err
		}
		out[id] = plays
	}
	return out, rows.Err()
}
