package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func scanIDs(rows *sql.Rows, err error) ([]uuid.UUID, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		if id, err := uuid.Parse(s); err == nil {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}

func (q *Tx) liveInside(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	return scanIDs(q.db.QueryContext(ctx, `
		WITH RECURSIVE tree(id) AS (
			SELECT id FROM entities WHERE parent_id = ? AND deleted_at IS NULL
			UNION
			SELECT e.id FROM entities e JOIN tree t ON e.parent_id = t.id WHERE e.deleted_at IS NULL
		)
		SELECT id FROM tree WHERE id != ?
		UNION
		SELECT t.id FROM entities t WHERE t.type = 'track' AND t.deleted_at IS NULL AND t.id != ?
			AND json_extract(t.properties, '$.file') IN (SELECT ? UNION SELECT id FROM tree)`,
		id.String(), id.String(), id.String(), id.String()))
}

func (q *Tx) refuseHidden(ctx context.Context, id uuid.UUID, along []uuid.UUID) error {
	err := q.reach(ctx, along...)
	if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	e, err := q.GetEntity(ctx, id, true)
	if err != nil {
		return err
	}
	return &domain.HoldsHiddenError{Type: e.Type}
}

func (q *Tx) Trash(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	if err := q.reach(ctx, id); err != nil {
		return nil, err
	}
	along, err := q.liveInside(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := q.refuseHidden(ctx, id, along); err != nil {
		return nil, err
	}
	for _, each := range append([]uuid.UUID{id}, along...) {
		if err := q.setDeleted(ctx, each, true); err != nil {
			return nil, err
		}
	}
	return along, nil
}

func (q *Queries) LastDeletion(ctx context.Context, id uuid.UUID) (*uuid.UUID, error) {
	found, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM activity WHERE entity_id = ? AND action = ? AND undone_at IS NULL ORDER BY created_at DESC, id DESC LIMIT 1`,
		id.String(), domain.ActionDeleted))
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (q *Tx) Restore(ctx context.Context, id uuid.UUID, deletion *uuid.UUID) error {
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	var along []uuid.UUID
	if deletion != nil {
		var err error
		if along, err = scanIDs(q.db.QueryContext(ctx,
			`SELECT e.id FROM activity a, json_each(a.changes_json, '$.cascade') c JOIN entities e ON e.id = c.value
			 WHERE a.id = ? AND e.deleted_at IS NOT NULL ORDER BY c.key`, deletion.String())); err != nil {
			return err
		}
	}
	if err := q.refuseHidden(ctx, id, along); err != nil {
		return err
	}
	if err := q.setDeleted(ctx, id, false); err != nil {
		return err
	}
	for _, each := range along {
		if err := q.setDeleted(ctx, each, false); err != nil {
			return err
		}
	}
	_, err := q.db.ExecContext(ctx,
		`UPDATE entities AS e SET parent_id = NULL, locked = NOT `+isOpen("e")+`
		 WHERE e.id = ? AND e.parent_id IN (SELECT id FROM entities WHERE deleted_at IS NOT NULL)`, id.String())
	return err
}

func (q *Tx) setDeleted(ctx context.Context, id uuid.UUID, deleted bool) error {
	now := formatTime(time.Now())
	query, args := `UPDATE entities SET deleted_at = NULL, updated_at = ? WHERE id = ? AND deleted_at IS NOT NULL`, []any{now, id.String()}
	if deleted {
		query, args = `UPDATE entities SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, []any{now, now, id.String()}
	}
	res, err := q.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return domain.ErrNotFound
	}
	return q.SyncFTS(ctx, id)
}

func (q *Queries) TracksOfFile(ctx context.Context, fileID uuid.UUID, includeDeleted bool) ([]uuid.UUID, error) {
	query := `SELECT e.id FROM entities e WHERE e.type = 'track' AND json_extract(e.properties, '$.file') = ? AND ` + q.sees("e")
	if !includeDeleted {
		query += ` AND e.deleted_at IS NULL`
	}
	return scanIDs(q.db.QueryContext(ctx, query+` ORDER BY e.created_at`, fileID.String()))
}

func (q *Queries) IsLive(ctx context.Context, id uuid.UUID) (bool, error) {
	var live bool
	err := q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entities e WHERE e.id = ? AND e.deleted_at IS NULL AND `+q.sees("e")+`)`, id.String()).Scan(&live)
	return live, err
}

func (q *Queries) AnyLocked(ctx context.Context, ids ...*uuid.UUID) (bool, error) {
	for _, id := range ids {
		if id == nil {
			continue
		}
		var locked bool
		if err := q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entities e WHERE e.id = ? AND NOT `+isOpen("e")+`)`, id.String()).Scan(&locked); err != nil || locked {
			return locked, err
		}
	}
	return false, nil
}

func (q *Tx) SetParent(ctx context.Context, id uuid.UUID, parent *uuid.UUID) error {
	var p any
	if parent != nil {
		if err := q.reach(ctx, *parent); err != nil {
			return err
		}
		p = parent.String()
	}
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE entities SET parent_id = ? WHERE id = ?`, p, id.String())
	return err
}

type TrashedEntity struct {
	ID       uuid.UUID
	Type     string
	Metadata map[string]any
}

func (q *Admin) TrashedBefore(ctx context.Context, cutoff time.Time, limit int) ([]TrashedEntity, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, type, metadata FROM entities WHERE deleted_at IS NOT NULL AND deleted_at < ? ORDER BY deleted_at LIMIT ?`,
		formatTime(cutoff), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TrashedEntity
	for rows.Next() {
		var idStr, typ, md string
		if err := rows.Scan(&idStr, &typ, &md); err != nil {
			return nil, err
		}
		id, err := uuid.Parse(idStr)
		if err != nil {
			return nil, err
		}
		out = append(out, TrashedEntity{ID: id, Type: typ, Metadata: parseJSONMap(md)})
	}
	return out, rows.Err()
}

func (q *Admin) Purge(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	ph, args := idArgs(ids)
	for _, stmt := range []struct {
		query string
		args  []any
	}{
		{`UPDATE entities AS e SET locked = 1 WHERE e.deleted_at IS NOT NULL AND e.locked = 0
			AND (e.parent_id IN (` + ph + `) OR json_extract(e.properties, '$.file') IN (` + ph + `)) AND NOT ` + isOpen("e"), slices.Concat(args, args)},
		{`DELETE FROM activity WHERE entity_id IN (` + ph + `)`, args},
		{`DELETE FROM entities WHERE deleted_at IS NOT NULL AND id IN (` + ph + `)`, args},
	} {
		if _, err := q.db.ExecContext(ctx, stmt.query, stmt.args...); err != nil {
			return err
		}
	}
	return nil
}

func (q *Admin) BlobInUse(ctx context.Context, key string) (bool, error) {
	var hit bool
	err := q.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM entities WHERE deleted_at IS NULL AND json_extract(metadata, '$.thumb') = ?)`, key).Scan(&hit)
	return hit, err
}

func (q *Admin) ExpiredUploads(ctx context.Context, now time.Time) ([]Upload, error) {
	ids, err := scanIDs(q.db.QueryContext(ctx, `SELECT id FROM uploads WHERE expires_at < ?`, formatTime(now)))
	if err != nil {
		return nil, err
	}
	out := make([]Upload, 0, len(ids))
	for _, id := range ids {
		u, err := q.GetUpload(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *u)
	}
	return out, nil
}

func (q *Admin) PurgeExpiredAccess(ctx context.Context, now time.Time) error {
	ts := formatTime(now)
	for _, stmt := range []string{
		`DELETE FROM sessions WHERE expires_at < ? OR revoked_at IS NOT NULL`,
		`DELETE FROM login_challenges WHERE expires_at < ?`,
		`DELETE FROM account_links WHERE expires_at < ?`,
		`DELETE FROM oauth_grants WHERE refresh_hash IS NULL AND (code_expires IS NULL OR code_expires < ?)`,
		`DELETE FROM file_links WHERE expires_at < ?`,
	} {
		if _, err := q.db.ExecContext(ctx, stmt, ts); err != nil {
			return err
		}
	}
	return nil
}

func (q *Queries) FindByTitle(ctx context.Context, typ, title string) (uuid.UUID, bool, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT e.id, e.title FROM entities e WHERE e.type = ? AND e.deleted_at IS NULL AND `+q.sees("e")+` ORDER BY e.created_at, e.id`, typ)
	if err != nil {
		return uuid.Nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var idStr, t string
		if err := rows.Scan(&idStr, &t); err != nil {
			return uuid.Nil, false, err
		}
		if strings.EqualFold(t, title) {
			id, err := uuid.Parse(idStr)
			return id, err == nil, err
		}
	}
	return uuid.Nil, false, rows.Err()
}
