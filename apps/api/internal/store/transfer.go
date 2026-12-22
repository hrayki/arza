package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
)

type ExternalID struct {
	EntityID   uuid.UUID `json:"entity_id"`
	Provider   string    `json:"provider"`
	ExternalID string    `json:"external_id"`
}

type Listen struct {
	ID       uuid.UUID `json:"id"`
	TrackID  uuid.UUID `json:"track_id"`
	PlayedAt time.Time `json:"played_at"`
	Seconds  float64   `json:"duration_s"`
}

type Whole struct{ q *Queries }

func (s *Store) Frozen(ctx context.Context, read func(*Whole) error) (err error) {
	d, err := db.OpenReader(ctx, s.db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Close()) }()
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		if undo := tx.Rollback(); undo != nil && !errors.Is(undo, sql.ErrTxDone) {
			err = errors.Join(err, undo)
		}
	}()
	var pinned int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM settings`).Scan(&pinned); err != nil {
		return err
	}
	return read(&Whole{&Queries{db: tx, who: domain.Server}})
}

func each[T any](ctx context.Context, w *Whole, use func(T) error, scan func(*sql.Rows, *T) error, query string, args ...any) error {
	rows, err := w.q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v T
		if err := scan(rows, &v); err != nil {
			return err
		}
		if err := use(v); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (w *Whole) Settings(ctx context.Context) (map[string]any, error) { return w.q.GetSettings(ctx) }

func (w *Whole) EachItem(ctx context.Context, use func(domain.Entity) error) error {
	return each(ctx, w, use, scanItem, `SELECT `+entityColumns+` FROM entities e ORDER BY e.id`)
}

func (w *Whole) LiveTypes(ctx context.Context) ([]domain.Type, error) {
	var types []domain.Type
	err := each(ctx, w, func(typ domain.Type) error {
		types = append(types, typ)
		return nil
	}, func(rows *sql.Rows, typ *domain.Type) error { return rows.Scan(typ) }, `SELECT DISTINCT type FROM entities WHERE deleted_at IS NULL ORDER BY type`)
	return types, err
}

func (w *Whole) EachLiveItemOf(ctx context.Context, typ domain.Type, use func(domain.Entity) error) error {
	return each(ctx, w, use, scanItem, `SELECT `+entityColumns+` FROM entities e WHERE e.type = ? AND e.deleted_at IS NULL ORDER BY e.id`, typ)
}

func scanItem(rows *sql.Rows, e *domain.Entity) error {
	found, err := scanEntity(rows)
	if err == nil {
		*e = *found
	}
	return err
}

type Text struct {
	ID   uuid.UUID
	Text string
}

func scanText(rows *sql.Rows, t *Text) error { return rows.Scan(&t.ID, &t.Text) }

func (w *Whole) EachFileText(ctx context.Context, use func(Text) error) error {
	return each(ctx, w, use, scanText, `SELECT entity_id, text FROM file_texts`)
}

func (w *Whole) Covers(ctx context.Context) (map[string]bool, error) { return coversInUse(ctx, w.q.db) }

func (w *Whole) EachArticleCopy(ctx context.Context, use func(Text) error) error {
	return each(ctx, w, use, scanText, `SELECT entity_id, html FROM article_copies`)
}

func (w *Whole) EachRelation(ctx context.Context, use func(domain.Relation) error) error {
	return each(ctx, w, use, scanRelation, relationColumns+` FROM relations r`)
}

func (w *Whole) EachExternalID(ctx context.Context, use func(ExternalID) error) error {
	return each(ctx, w, use, func(rows *sql.Rows, x *ExternalID) error { return rows.Scan(&x.EntityID, &x.Provider, &x.ExternalID) },
		`SELECT entity_id, provider, external_id FROM external_ids`)
}

func (w *Whole) EachListen(ctx context.Context, use func(Listen) error) error {
	return each(ctx, w, use, func(rows *sql.Rows, l *Listen) error {
		var played string
		err := rows.Scan(&l.ID, &l.TrackID, &played, &l.Seconds)
		l.PlayedAt = parseTime(played)
		return err
	}, `SELECT id, track_id, played_at, duration_s FROM music_listens`)
}

func (w *Whole) EachActivity(ctx context.Context, use func(domain.Activity) error) error {
	return each(ctx, w, use, scanActivity, activityColumns+` FROM activity a ORDER BY a.id`)
}

func (w *Whole) EachNotification(ctx context.Context, use func(domain.Notification) error) error {
	return each(ctx, w, use, scanNotification, notificationColumns+` FROM notifications`)
}

func (q *Admin) InAnyOrder(ctx context.Context) error {
	_, err := q.db.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`)
	return err
}

type KnownItem struct {
	Type    domain.Type
	Trashed bool
}

func (q *Admin) KnownItems(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]KnownItem, error) {
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT id, type, deleted_at IS NOT NULL FROM entities WHERE id IN (SELECT value FROM json_each(?))`, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := map[uuid.UUID]KnownItem{}
	for rows.Next() {
		var id uuid.UUID
		var item KnownItem
		if err := rows.Scan(&id, &item.Type, &item.Trashed); err != nil {
			return nil, err
		}
		known[id] = item
	}
	return known, rows.Err()
}

func (q *Admin) DropUnusedFolder(ctx context.Context, id uuid.UUID) (bool, error) {
	var unused bool
	if err := q.db.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM entities WHERE parent_id = ?1)
		AND NOT EXISTS (SELECT 1 FROM relations WHERE source_id = ?1 OR target_id = ?1)
		AND NOT EXISTS (SELECT 1 FROM uploads WHERE folder_id = ?1 AND file_id IS NULL)`, id.String()).Scan(&unused); err != nil || !unused {
		return false, err
	}
	var row sql.NullInt64
	if err := q.db.QueryRowContext(ctx, `SELECT id FROM search_rows WHERE entity_id = ?`, id.String()).Scan(&row); err != nil && !isNoRows(err) {
		return false, err
	}
	if err := q.dropSearchRow(ctx, row.Int64); err != nil {
		return false, err
	}
	_, err := q.db.ExecContext(ctx, `DELETE FROM entities WHERE id = ?`, id.String())
	return err == nil, err
}

func (q *Admin) RestoreItem(ctx context.Context, e *domain.Entity) error {
	row, err := storedForm(e)
	if err != nil {
		return err
	}
	return q.insertEntity(ctx, e, row)
}

func (q *Admin) RestoreFileText(ctx context.Context, t Text) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO file_texts (entity_id, text) VALUES (?, ?) ON CONFLICT DO NOTHING`, t.ID.String(), t.Text)
	return err
}

func (q *Admin) RestoreRelation(ctx context.Context, r domain.Relation) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO relations (id, source_id, target_id, type, position, label, created_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		r.ID.String(), r.SourceID.String(), r.TargetID.String(), r.Type, r.Position, r.Label, domain.Timestamp(r.CreatedAt))
	return err
}

func (q *Admin) SyncSearch(ctx context.Context, ids []uuid.UUID) error {
	for _, id := range ids {
		if _, err := q.syncOne(ctx, id, false); err != nil {
			return err
		}
	}
	return nil
}

func (q *Admin) RestoreListen(ctx context.Context, l Listen) error {
	_, err := q.db.ExecContext(ctx, `INSERT INTO music_listens (id, track_id, played_at, duration_s) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		l.ID.String(), l.TrackID.String(), domain.Timestamp(l.PlayedAt), max(l.Seconds, 0))
	return err
}

func (q *Admin) RestoreActivity(ctx context.Context, a domain.Activity) error {
	changes, err := objectJSON(a.Changes)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, undone_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		a.ID.String(), optID(a.EntityID), string(a.ActorKind), a.ActorID, a.ActorLabel, a.Action, changes, optTime(a.UndoneAt), domain.Timestamp(a.CreatedAt))
	return err
}
