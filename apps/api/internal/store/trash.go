package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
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
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("an item has the id %q: %w", s, err)
		}
		out = append(out, id)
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
			 WHERE a.id = ? AND e.deleted_at <= a.created_at ORDER BY c.key`, deletion.String())); err != nil {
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
	now := domain.Timestamp(time.Now())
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
	return q.syncSearch(ctx, id)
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

func (q *Admin) TrashedBefore(ctx context.Context, cutoff time.Time, limit int) ([]domain.Entity, error) {
	return q.entities(ctx, `SELECT `+entityColumns+` FROM entities e WHERE e.deleted_at IS NOT NULL AND e.deleted_at < ? ORDER BY e.deleted_at LIMIT ?`,
		domain.Timestamp(cutoff), limit)
}

func (q *Admin) Purge(ctx context.Context, ids []uuid.UUID) error {
	in, err := jsonList(ids)
	if err != nil {
		return err
	}
	for _, stmt := range []string{
		`UPDATE entities AS e SET locked = 1 WHERE e.deleted_at IS NOT NULL AND e.locked = 0
			AND (e.parent_id IN (SELECT value FROM json_each(?1)) OR json_extract(e.properties, '$.file') IN (SELECT value FROM json_each(?1))) AND NOT ` + isOpen("e"),
		`DELETE FROM activity WHERE entity_id IN (SELECT value FROM json_each(?1))`,
		`DELETE FROM entities WHERE deleted_at IS NOT NULL AND id IN (SELECT value FROM json_each(?1))`,
	} {
		if _, err := q.db.ExecContext(ctx, stmt, in); err != nil {
			return err
		}
	}
	return nil
}

func (q *Admin) PurgeExpiredAccess(ctx context.Context, now time.Time) error {
	ts := domain.Timestamp(now)
	for _, stmt := range []string{
		`DELETE FROM sessions WHERE expires_at < ? OR revoked_at IS NOT NULL`,
		`DELETE FROM login_challenges WHERE expires_at < ?`,
		`DELETE FROM account_links WHERE expires_at < ?`,
		`DELETE FROM oauth_grants WHERE revoked_at IS NOT NULL OR (refresh_hash IS NULL AND (code_expires IS NULL OR code_expires < ?))`,
		`DELETE FROM api_tokens WHERE revoked_at IS NOT NULL OR expires_at < ?`,
		`DELETE FROM file_links WHERE expires_at < ?`,
	} {
		if _, err := q.db.ExecContext(ctx, stmt, ts); err != nil {
			return err
		}
	}
	return nil
}

func (q *Queries) FindByTitle(ctx context.Context, typ domain.Type, title string) (uuid.UUID, bool, error) {
	ids, err := q.titled(ctx, typ, title)
	if err != nil || len(ids) == 0 {
		return uuid.Nil, false, err
	}
	return ids[0], true, nil
}

func (q *Queries) titled(ctx context.Context, typ domain.Type, title string) ([]uuid.UUID, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT e.id, e.title FROM entities e WHERE e.type = ? AND e.deleted_at IS NULL AND `+q.sees("e")+` ORDER BY e.created_at, e.id`, typ)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var t string
		if err := rows.Scan(&id, &t); err != nil {
			return nil, err
		}
		if strings.EqualFold(t, title) {
			out = append(out, id)
		}
	}
	return out, rows.Err()
}
