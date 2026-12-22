package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Admin) NotifyOnce(ctx context.Context, n domain.Notification) (bool, error) {
	var told bool
	if err := q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM notifications WHERE created_at > ? AND kind = ? AND entity_id = ? AND body = ?)`,
		domain.Timestamp(time.Now().Add(-remembered)), n.Kind, optID(n.EntityID), n.Body).Scan(&told); err != nil || told {
		return false, err
	}
	n.ID, n.CreatedAt = domain.NewID(), time.Now()
	return true, q.InsertNotification(ctx, n)
}

const remembered = 7 * 24 * time.Hour

func (q *Admin) InsertNotification(ctx context.Context, n domain.Notification) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO notifications (id, kind, title, body, entity_id, created_at, read_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		n.ID.String(), n.Kind, n.Title, n.Body, optID(n.EntityID), domain.Timestamp(n.CreatedAt), optTime(n.ReadAt))
	return err
}

func (q *Queries) seesNotification() string {
	return `(entity_id IS NULL OR ` + q.seesID("entity_id") + `)`
}

const notificationColumns = `SELECT id, kind, title, body, entity_id, created_at, read_at`

func scanNotification(rows *sql.Rows, n *domain.Notification) error {
	var created string
	var entity, read sql.NullString
	if err := rows.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &entity, &created, &read); err != nil {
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
		var n domain.Notification
		if err := scanNotification(rows, &n); err != nil {
			return nil, err
		}
		out = append(out, n)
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
