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
	Plays      int
	Seconds    float64
	LastPlayed time.Time
}

type RecentListenRow struct {
	TrackID  uuid.UUID
	PlayedAt time.Time
	Duration float64
}

func (q *Queries) InsertListen(ctx context.Context, trackID uuid.UUID, durationS float64) error {
	if durationS < 0 {
		durationS = 0
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO music_listens (id, track_id, played_at, duration_s) VALUES (?, ?, ?, ?)`,
		domain.NewID().String(), trackID.String(), formatTime(time.Now()), durationS)
	return err
}

func (q *Queries) MusicListenCounts(ctx context.Context, since *time.Time, excludeLocked bool) ([]TrackListenCount, error) {
	query := ""
	if excludeLocked {
		query = lockedTreeCTE
	}
	query += `SELECT ml.track_id, COUNT(*), COALESCE(SUM(ml.duration_s), 0), MAX(ml.played_at)
		FROM music_listens ml
		JOIN entities e ON e.id = ml.track_id AND e.deleted_at IS NULL`
	var args []any
	if since != nil {
		query += ` WHERE ml.played_at >= ?`
		args = append(args, formatTime(*since))
		if excludeLocked {
			query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
		}
	} else if excludeLocked {
		query += ` WHERE e.id NOT IN (SELECT id FROM locked_tree)`
	}
	query += ` GROUP BY ml.track_id ORDER BY COUNT(*) DESC, MAX(ml.played_at) DESC`
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrackListenCount{}
	for rows.Next() {
		var idStr, lastStr string
		var plays int
		var secs float64
		if err := rows.Scan(&idStr, &plays, &secs, &lastStr); err != nil {
			return nil, err
		}
		tid, err := uuid.Parse(idStr)
		if err != nil {
			continue
		}
		out = append(out, TrackListenCount{
			TrackID:    tid,
			Plays:      plays,
			Seconds:    secs,
			LastPlayed: parseTime(lastStr),
		})
	}
	return out, rows.Err()
}

func (q *Queries) RecentListens(ctx context.Context, since *time.Time, excludeLocked bool, limit int) ([]RecentListenRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := ""
	if excludeLocked {
		query = lockedTreeCTE
	}
	query += `SELECT ml.track_id, ml.played_at, ml.duration_s
		FROM music_listens ml
		JOIN entities e ON e.id = ml.track_id AND e.deleted_at IS NULL`
	var args []any
	if since != nil {
		query += ` WHERE ml.played_at >= ?`
		args = append(args, formatTime(*since))
		if excludeLocked {
			query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
		}
	} else if excludeLocked {
		query += ` WHERE e.id NOT IN (SELECT id FROM locked_tree)`
	}
	query += ` ORDER BY ml.played_at DESC LIMIT ?`
	args = append(args, limit)
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RecentListenRow{}
	for rows.Next() {
		var idStr, playedStr string
		var dur sql.NullFloat64
		if err := rows.Scan(&idStr, &playedStr, &dur); err != nil {
			return nil, err
		}
		tid, err := uuid.Parse(idStr)
		if err != nil {
			continue
		}
		out = append(out, RecentListenRow{
			TrackID:  tid,
			PlayedAt: parseTime(playedStr),
			Duration: dur.Float64,
		})
	}
	return out, rows.Err()
}
