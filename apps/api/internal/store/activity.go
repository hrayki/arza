package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Tx) Record(ctx context.Context, entityID *uuid.UUID, action string, changes map[string]any) error {
	var eid any
	if entityID != nil {
		eid = entityID.String()
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, created_at)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6,
			CASE WHEN EXISTS (SELECT 1 FROM entities e WHERE e.id = ?2 AND NOT `+isOpen("e")+`) THEN json_set(?7, '$.locked', json('true')) ELSE ?7 END, ?8)`,
		domain.NewID().String(), eid, string(q.who.Actor.Kind), q.who.Actor.ID, q.who.Actor.Label, action, mustJSON(changes), formatTime(time.Now()))
	return err
}

func (q *Queries) seesActivity() string {
	if q.who.SeesLocked() {
		return "1"
	}
	cond := `a.action != '` + domain.ActionFetched + `' AND (a.entity_id IS NULL OR ` + q.seesID("a.entity_id") + `)`
	for _, path := range []string{"$.target", "$.before.parent_id", "$.after.parent_id"} {
		id := `json_extract(a.changes_json, '` + path + `')`
		cond += ` AND (` + id + ` IS NULL OR ` + q.seesID(id) + `)`
	}
	for _, path := range []string{"$.locked", "$.before.locked", "$.after.locked"} {
		cond += ` AND NOT COALESCE(json_extract(a.changes_json, '` + path + `'), 0)`
	}
	return cond
}

func (q *Queries) activity(ctx context.Context, where, rest string, args ...any) ([]domain.Activity, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT a.id, a.entity_id, a.actor_kind, a.actor_id, a.actor_label, a.action, a.changes_json, a.undone_at, a.created_at
		 FROM activity a WHERE `+where+` AND `+q.seesActivity()+` `+rest, args...)
	if err != nil {
		return nil, err
	}
	out := []domain.Activity{}
	for rows.Next() {
		var a domain.Activity
		var changesJSON, created string
		var entityID, undone sql.NullString
		if err := rows.Scan(&a.ID, &entityID, &a.ActorKind, &a.ActorID, &a.ActorLabel, &a.Action, &changesJSON, &undone, &created); err != nil {
			rows.Close()
			return nil, err
		}
		a.EntityID, a.Changes = parseOptID(entityID), parseJSONMap(changesJSON)
		a.UndoneAt, a.CreatedAt = parseOptTime(undone), parseTime(created)
		out = append(out, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, q.withoutHiddenMentions(ctx, out)
}

func (q *Queries) withoutHiddenMentions(ctx context.Context, list []domain.Activity) error {
	if q.who.SeesLocked() {
		return nil
	}
	var ids []uuid.UUID
	for i := range list {
		mentions(&list[i], func(id uuid.UUID) bool {
			ids = append(ids, id)
			return true
		})
	}
	seen, err := q.visible(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		mentions(&list[i], func(id uuid.UUID) bool { return seen[id] })
	}
	return nil
}

func mentions(a *domain.Activity, keep func(id uuid.UUID) bool) {
	for key, v := range a.Changes {
		switch v := v.(type) {
		case []any:
			a.Changes[key] = slices.DeleteFunc(v, func(item any) bool {
				if m, ok := item.(map[string]any); ok {
					item = m["id"]
				}
				id, ok := refID(item)
				return ok && !keep(id)
			})
		case map[string]any:
			props, _ := v["properties"].(map[string]any)
			for name, value := range props {
				if id, ok := refID(value); ok && !keep(id) {
					if key == "before" {
						a.Withhold(name, value)
					}
					delete(props, name)
				}
			}
		}
	}
}

func (q *Queries) ListActivity(ctx context.Context, entityID *uuid.UUID, action string, limit, offset int) ([]domain.Activity, error) {
	if limit <= 0 {
		limit = 50
	}
	where, args := "1", []any{}
	if entityID != nil {
		where += " AND a.entity_id = ?"
		args = append(args, entityID.String())
	}
	if action != "" {
		where += " AND a.action = ? AND a.undone_at IS NULL"
		args = append(args, action)
	}
	args = append(args, min(limit, 200), max(0, offset))
	return q.activity(ctx, where, `ORDER BY a.created_at DESC, a.id DESC LIMIT ? OFFSET ?`, args...)
}

func (q *Queries) GetActivity(ctx context.Context, id uuid.UUID) (*domain.Activity, error) {
	found, err := q.activity(ctx, `a.id = ?`, ``, id.String())
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return &found[0], nil
}

func (a *Admin) AsMakerOf(ctx context.Context, id uuid.UUID) (*Tx, error) {
	maker := domain.Server
	err := a.db.QueryRowContext(ctx, `SELECT actor_kind, actor_id, actor_label FROM activity WHERE entity_id = ? AND action = ? ORDER BY created_at, id LIMIT 1`,
		id.String(), domain.ActionCreated).Scan(&maker.Actor.Kind, &maker.Actor.ID, &maker.Actor.Label)
	if err != nil && !isNoRows(err) {
		return nil, err
	}
	return a.As(maker), nil
}

func (q *Tx) MarkActivityUndone(ctx context.Context, id uuid.UUID) error {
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

func (q *Tx) InsertUpload(ctx context.Context, u *Upload) error {
	var fid any
	if u.FolderID != nil {
		if err := q.reach(ctx, *u.FolderID); err != nil {
			return err
		}
		fid = u.FolderID.String()
	}
	parts, err := json.Marshal(u.Parts)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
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
		 FROM uploads WHERE id = ? AND (folder_id IS NULL OR `+q.seesID("folder_id")+`)`, id.String()).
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
	u.FolderID = parseOptID(fid)
	return u, json.Unmarshal([]byte(partsJSON), &u.Parts)
}

func (q *Tx) RecordUploadPart(ctx context.Context, id uuid.UUID, part int, etag string) error {
	if _, err := q.GetUpload(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx,
		fmt.Sprintf(`UPDATE uploads SET parts_json = json_set(parts_json, '$."%d"', ?) WHERE id = ?`, part), etag, id.String())
	return err
}

func (q *Tx) DeleteUpload(ctx context.Context, id uuid.UUID) error {
	if _, err := q.GetUpload(ctx, id); err != nil {
		return err
	}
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

func (q *Admin) InsertNotification(ctx context.Context, n Notification) error {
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

func (q *Queries) seesNotification() string {
	return `(entity_id IS NULL OR ` + q.seesID("entity_id") + `)`
}

func (q *Queries) ListNotifications(ctx context.Context, limit int) ([]Notification, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, kind, title, body, entity_id, created_at, read_at FROM notifications WHERE `+q.seesNotification()+` ORDER BY created_at DESC LIMIT ?`, limit)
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
		id, err := uuid.Parse(idStr)
		if err != nil {
			return nil, err
		}
		out = append(out, Notification{
			ID: id, Kind: kind, Title: title, Body: body, EntityID: parseOptID(eidStr),
			CreatedAt: parseTime(created), ReadAt: parseOptTime(readAt),
		})
	}
	return out, rows.Err()
}

func (q *Tx) MarkNotificationRead(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE id = ? AND read_at IS NULL AND `+q.seesNotification(), formatTime(time.Now()), id.String())
	return err
}

func (q *Tx) MarkAllNotificationsRead(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE read_at IS NULL AND `+q.seesNotification(), formatTime(time.Now()))
	return err
}
