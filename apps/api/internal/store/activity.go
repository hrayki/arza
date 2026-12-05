package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/opendata"
)

func (q *Queries) RecordActivity(ctx context.Context, a domain.Activity) error {
	if a.ID == uuid.Nil {
		a.ID = domain.NewID()
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now().UTC()
	}
	var eid any
	if a.EntityID != nil {
		eid = a.EntityID.String()
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID.String(), eid, string(a.ActorKind), a.ActorID, a.ActorLabel, a.Action, mustJSON(a.Changes), formatTime(a.CreatedAt))
	return err
}

func (q *Queries) ListActivity(ctx context.Context, entityID *uuid.UUID, action string, limit, offset int) ([]domain.Activity, error) {
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	if offset < 0 {
		offset = 0
	}
	conds, args := []string{}, []any{}
	if entityID != nil {
		conds = append(conds, "entity_id = ?")
		args = append(args, entityID.String())
	}
	if action != "" {
		conds = append(conds, "action = ?", "undone_at IS NULL")
		args = append(args, action)
	}
	where := ""
	if len(conds) > 0 {
		where = "WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, limit, offset)
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, undone_at, created_at
		 FROM activity `+where+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Activity{}
	for rows.Next() {
		var idStr, actorKind, actorID, actorLabel, action, changesJSON, created string
		var eidStr, undone sql.NullString
		if err := rows.Scan(&idStr, &eidStr, &actorKind, &actorID, &actorLabel, &action, &changesJSON, &undone, &created); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		var eid *uuid.UUID
		if eidStr.Valid && eidStr.String != "" {
			e, _ := uuid.Parse(eidStr.String)
			eid = &e
		}
		out = append(out, domain.Activity{
			ID:         id,
			EntityID:   eid,
			ActorKind:  domain.ActorKind(actorKind),
			ActorID:    actorID,
			ActorLabel: actorLabel,
			Action:     action,
			Changes:    parseJSONMap(changesJSON),
			UndoneAt:   parseOptTime(undone),
			CreatedAt:  parseTime(created),
		})
	}
	return out, rows.Err()
}

func (q *Queries) GetActivity(ctx context.Context, id uuid.UUID) (*domain.Activity, error) {
	var idStr, actorKind, actorID, actorLabel, action, changesJSON, created string
	var eidStr, undone sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, undone_at, created_at
		 FROM activity WHERE id = ?`, id.String()).
		Scan(&idStr, &eidStr, &actorKind, &actorID, &actorLabel, &action, &changesJSON, &undone, &created)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	aid, _ := uuid.Parse(idStr)
	var eid *uuid.UUID
	if eidStr.Valid && eidStr.String != "" {
		e, _ := uuid.Parse(eidStr.String)
		eid = &e
	}
	return &domain.Activity{
		ID: aid, EntityID: eid, ActorKind: domain.ActorKind(actorKind),
		ActorID: actorID, ActorLabel: actorLabel, Action: action,
		Changes: parseJSONMap(changesJSON), UndoneAt: parseOptTime(undone), CreatedAt: parseTime(created),
	}, nil
}

func (q *Queries) MarkActivityUndone(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE activity SET undone_at = ? WHERE id = ?`, formatTime(time.Now()), id.String())
	return err
}

type Upload struct {
	ID          uuid.UUID
	Name        string
	Mime        string
	Size        int64
	ChunkSize   int
	FolderID    *uuid.UUID
	Key         string
	StoreUpload string
	Parts       map[int]string
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

func (u *Upload) PartCount() int {
	if u.ChunkSize <= 0 {
		return 1
	}
	return int((u.Size + int64(u.ChunkSize) - 1) / int64(u.ChunkSize))
}

func (q *Queries) InsertUpload(ctx context.Context, u *Upload) error {
	var fid any
	if u.FolderID != nil {
		fid = u.FolderID.String()
	}
	parts, _ := json.Marshal(u.Parts)
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO uploads (id, name, mime, size, chunk_size, folder_id, key, store_upload, parts_json, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID.String(), u.Name, u.Mime, u.Size, u.ChunkSize, fid, u.Key, u.StoreUpload, string(parts),
		formatTime(u.CreatedAt), formatTime(u.ExpiresAt))
	return err
}

func (q *Queries) GetUpload(ctx context.Context, id uuid.UUID) (*Upload, error) {
	var idStr, name, mime, key, su, partsJSON, created, exp string
	var fid sql.NullString
	var size int64
	var chunkSize int
	err := q.db.QueryRowContext(ctx,
		`SELECT id, name, mime, size, chunk_size, folder_id, key, store_upload, parts_json, created_at, expires_at
		 FROM uploads WHERE id = ?`, id.String()).
		Scan(&idStr, &name, &mime, &size, &chunkSize, &fid, &key, &su, &partsJSON, &created, &exp)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	uid, _ := uuid.Parse(idStr)
	u := &Upload{
		ID: uid, Name: name, Mime: mime, Size: size, ChunkSize: chunkSize,
		Key: key, StoreUpload: su, Parts: map[int]string{},
		CreatedAt: parseTime(created), ExpiresAt: parseTime(exp),
	}
	_ = json.Unmarshal([]byte(partsJSON), &u.Parts)
	if fid.Valid && fid.String != "" {
		f, _ := uuid.Parse(fid.String)
		u.FolderID = &f
	}
	return u, nil
}

func (q *Queries) RecordUploadPart(ctx context.Context, id uuid.UUID, part int, etag string) error {
	_, err := q.db.ExecContext(ctx,
		fmt.Sprintf(`UPDATE uploads SET parts_json = json_set(parts_json, '$."%d"', ?) WHERE id = ?`, part), etag, id.String())
	return err
}

func (q *Queries) DeleteUpload(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `DELETE FROM uploads WHERE id = ?`, id.String())
	return err
}

type Notification struct {
	ID        uuid.UUID  `json:"id"`
	Kind      string     `json:"kind"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	EntityID  *uuid.UUID `json:"entity_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
}

func (q *Queries) InsertNotification(ctx context.Context, n Notification) error {
	if n.ID == uuid.Nil {
		n.ID = domain.NewID()
	}
	var eid any
	if n.EntityID != nil {
		eid = n.EntityID.String()
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO notifications (id, kind, title, body, entity_id, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		n.ID.String(), n.Kind, n.Title, n.Body, eid, formatTime(time.Now()))
	return err
}

func (q *Queries) ListNotifications(ctx context.Context, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, kind, title, body, entity_id, created_at, read_at FROM notifications ORDER BY created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Notification{}
	for rows.Next() {
		var idStr, kind, title, body, created string
		var eidStr, readAt sql.NullString
		if err := rows.Scan(&idStr, &kind, &title, &body, &eidStr, &created, &readAt); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		var eid *uuid.UUID
		if eidStr.Valid && eidStr.String != "" {
			e, _ := uuid.Parse(eidStr.String)
			eid = &e
		}
		out = append(out, Notification{
			ID: id, Kind: kind, Title: title, Body: body, EntityID: eid,
			CreatedAt: parseTime(created), ReadAt: parseOptTime(readAt),
		})
	}
	return out, rows.Err()
}

func (q *Queries) MarkNotificationRead(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE id = ? AND read_at IS NULL`, formatTime(time.Now()), id.String())
	return err
}

func (q *Queries) MarkAllNotificationsRead(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE read_at IS NULL`, formatTime(time.Now()))
	return err
}

func (q *Queries) SaveFXRates(ctx context.Context, rates []opendata.Rate) error {
	if q.opendata == nil || len(rates) == 0 {
		return nil
	}
	tx, err := q.opendata.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO fx_rates (day, currency, per_eur) VALUES (?, ?, ?)`)
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	defer stmt.Close()
	for _, r := range rates {
		if _, err := stmt.ExecContext(ctx, r.Day.Format("2006-01-02"), r.Currency, r.PerEUR); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	_, _ = tx.ExecContext(ctx, `INSERT OR REPLACE INTO opendata_meta (key, updated_at) VALUES ('fx_rates', ?)`, formatTime(time.Now()))
	return tx.Commit()
}

func (q *Queries) LatestFXDate(ctx context.Context) (*time.Time, error) {
	if q.opendata == nil {
		return nil, nil
	}
	var day sql.NullString
	if err := q.opendata.QueryRowContext(ctx, `SELECT MAX(day) FROM fx_rates`).Scan(&day); err != nil || !day.Valid {
		return nil, err
	}
	t, err := time.Parse("2006-01-02", day.String)
	if err != nil {
		return nil, nil
	}
	return &t, nil
}

func (q *Queries) FXRate(ctx context.Context, from, to, day string) (float64, bool) {
	if from == to {
		return 1, true
	}
	if q.opendata == nil {
		return 0, false
	}
	rateOf := func(cur string) (float64, bool) {
		if cur == "EUR" {
			return 1, true
		}
		var v float64
		err := q.opendata.QueryRowContext(ctx,
			`SELECT per_eur FROM fx_rates WHERE currency = ? AND day <= ? ORDER BY day DESC LIMIT 1`,
			cur, day).Scan(&v)
		if err != nil {
			err = q.opendata.QueryRowContext(ctx,
				`SELECT per_eur FROM fx_rates WHERE currency = ? ORDER BY day DESC LIMIT 1`, cur).Scan(&v)
		}
		return v, err == nil && v > 0
	}
	rFrom, ok1 := rateOf(from)
	rTo, ok2 := rateOf(to)
	if !ok1 || !ok2 {
		return 0, false
	}
	return rTo / rFrom, true
}
