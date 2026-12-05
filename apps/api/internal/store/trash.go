package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"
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

func (q *Queries) LiveDescendants(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	return scanIDs(q.db.QueryContext(ctx, `
		WITH RECURSIVE tree(id) AS (
			SELECT id FROM entities WHERE parent_id = ? AND deleted_at IS NULL
			UNION
			SELECT e.id FROM entities e JOIN tree t ON e.parent_id = t.id WHERE e.deleted_at IS NULL
		)
		SELECT id FROM tree WHERE id != ?`, id.String(), id.String()))
}

func (q *Queries) TracksOfFile(ctx context.Context, fileID uuid.UUID, includeDeleted bool) ([]uuid.UUID, error) {
	query := `SELECT id FROM entities WHERE type = 'track' AND json_extract(properties, '$.file') = ?`
	if !includeDeleted {
		query += ` AND deleted_at IS NULL`
	}
	return scanIDs(q.db.QueryContext(ctx, query+` ORDER BY created_at`, fileID.String()))
}

func (q *Queries) IDsOfType(ctx context.Context, ids []uuid.UUID, typ string) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, typ)
	for _, id := range ids {
		args = append(args, id.String())
	}
	return scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM entities WHERE type = ? AND id IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, args...))
}

func (q *Queries) IsDeleted(ctx context.Context, id uuid.UUID) (bool, error) {
	var deleted sql.NullString
	err := q.db.QueryRowContext(ctx, `SELECT deleted_at FROM entities WHERE id = ?`, id.String()).Scan(&deleted)
	if isNoRows(err) {
		return false, nil
	}
	return deleted.Valid, err
}

func (q *Queries) SetParent(ctx context.Context, id uuid.UUID, parent *uuid.UUID) error {
	var p any
	if parent != nil {
		p = parent.String()
	}
	_, err := q.db.ExecContext(ctx, `UPDATE entities SET parent_id = ? WHERE id = ?`, p, id.String())
	return err
}

type TrashedEntity struct {
	ID       uuid.UUID
	Type     string
	Metadata map[string]any
}

func (q *Queries) TrashedBefore(ctx context.Context, cutoff time.Time, limit int) ([]TrashedEntity, error) {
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
		id, _ := uuid.Parse(idStr)
		out = append(out, TrashedEntity{ID: id, Type: typ, Metadata: parseJSONMap(md)})
	}
	return out, rows.Err()
}

func (q *Queries) PurgeEntity(ctx context.Context, id uuid.UUID) error {
	if _, err := q.db.ExecContext(ctx, `DELETE FROM activity WHERE entity_id = ?`, id.String()); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `DELETE FROM entities WHERE id = ? AND deleted_at IS NOT NULL`, id.String())
	return err
}

func (q *Queries) BlobInUse(ctx context.Context, key string) (bool, error) {
	var hit bool
	err := q.db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM entities WHERE deleted_at IS NULL AND json_extract(metadata, '$.thumb') = ?)`, key).Scan(&hit)
	return hit, err
}

func (q *Queries) ExpiredUploads(ctx context.Context, now time.Time) ([]Upload, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT id FROM uploads WHERE expires_at < ?`, formatTime(now))
	ids, err := scanIDs(rows, err)
	if err != nil {
		return nil, err
	}
	out := make([]Upload, 0, len(ids))
	for _, id := range ids {
		if u, err := q.GetUpload(ctx, id); err == nil {
			out = append(out, *u)
		}
	}
	return out, nil
}

func (q *Queries) PurgeExpiredAccess(ctx context.Context, now time.Time) error {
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
		`SELECT id, title FROM entities WHERE type = ? AND deleted_at IS NULL ORDER BY created_at, id`, typ)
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
