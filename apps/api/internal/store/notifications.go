package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
)

type Notification struct {
	domain.Notification
	Occasion string `json:"occasion,omitempty"`
}

func (q *Admin) InsertNotification(ctx context.Context, n Notification) (added bool, err error) {
	res, err := q.db.ExecContext(ctx, `INSERT INTO notifications (id, kind, title, body, entity_id, created_at, read_at, occasion) VALUES (?, ?, ?, ?, ?, ?, ?, NULLIF(?, '')) ON CONFLICT DO NOTHING`,
		n.ID.String(), n.Kind, n.Title, n.Body, optID(n.EntityID), domain.Timestamp(n.CreatedAt), optTime(n.ReadAt), n.Occasion)
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	return rows > 0, err
}

func (q *Admin) FillOccasions(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx, db.FillOccasions)
	return err
}

func (q *Admin) DeleteNotificationsBefore(ctx context.Context, cutoff time.Time) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM notifications WHERE created_at < ?`, domain.Timestamp(cutoff))
	return err
}

func (q *Queries) seesNotification() string {
	return `(entity_id IS NULL OR ` + q.seesID("entity_id") + `)`
}

const notificationColumns = `SELECT id, kind, title, body, entity_id, created_at, read_at, COALESCE(occasion, '')`

func scanNotification(rows *sql.Rows, n *Notification) error {
	var created string
	var entity, read sql.NullString
	if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &entity, &created, &read, &n.Occasion); err != nil {
		return err
	}
	n.EntityID, n.CreatedAt, n.ReadAt = parseOptID(entity), parseTime(created), parseOptTime(read)
	return nil
}

func (q *Queries) ListNotifications(ctx context.Context, limit int) ([]domain.Notification, error) {
	rows, err := q.db.QueryContext(ctx, notificationColumns+` FROM notifications WHERE `+q.seesNotification()+` ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Notification{}
	for rows.Next() {
		var n Notification
		if err := scanNotification(rows, &n); err != nil {
			return nil, err
		}
		out = append(out, n.Notification)
	}
	return out, rows.Err()
}

func (q *Tx) MarkNotificationRead(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE id = ? AND read_at IS NULL AND `+q.seesNotification(), domain.Timestamp(time.Now()), id.String())
	return err
}

func (q *Tx) MarkAllNotificationsRead(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE read_at IS NULL AND `+q.seesNotification(), domain.Timestamp(time.Now()))
	return err
}

func (q *Admin) UpsertPushDevice(ctx context.Context, token string, sessionID uuid.UUID, name string) error {
	now := domain.Timestamp(time.Now())
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO push_devices (token, session_id, name, created_at, last_seen_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(token) DO UPDATE SET session_id = excluded.session_id, name = excluded.name, last_seen_at = excluded.last_seen_at`,
		token, sessionID.String(), name, now, now)
	return err
}

func (q *Admin) ListPushTokens(ctx context.Context) ([]string, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT d.token, s.expires_at FROM push_devices d JOIN sessions s ON s.id = d.session_id WHERE s.revoked_at IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now()
	var out []string
	for rows.Next() {
		var t, exp string
		if err := rows.Scan(&t, &exp); err != nil {
			return nil, err
		}
		if now.Before(parseTime(exp)) {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (q *Admin) DeleteSignedOutPushDevices(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx,
		`DELETE FROM push_devices WHERE session_id IN (SELECT id FROM sessions WHERE revoked_at IS NOT NULL OR expires_at < ?)`,
		domain.Timestamp(time.Now().Add(-time.Minute)))
	return err
}

func (q *Admin) DeletePushDevice(ctx context.Context, token string) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM push_devices WHERE token = ?`, token)
	return err
}
