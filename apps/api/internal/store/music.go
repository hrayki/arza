package store

import (
	"context"
	"database/sql"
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

func (q *Tx) InsertListen(ctx context.Context, trackID uuid.UUID, durationS float64) error {
	if err := q.reach(ctx, trackID); err != nil {
		return err
	}
	if durationS < 0 {
		durationS = 0
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO music_listens (id, track_id, played_at, duration_s) VALUES (?, ?, ?, ?)`,
		domain.NewID().String(), trackID.String(), domain.Timestamp(time.Now()), durationS)
	return err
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
