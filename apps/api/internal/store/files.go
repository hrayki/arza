package store

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Tx) SetFileText(ctx context.Context, id uuid.UUID, text string) error {
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	if text == "" {
		if _, err := q.db.ExecContext(ctx, `DELETE FROM file_texts WHERE entity_id = ?`, id.String()); err != nil {
			return err
		}
	} else {
		_, err := q.db.ExecContext(ctx,
			`INSERT INTO file_texts (entity_id, text) VALUES (?, ?) ON CONFLICT(entity_id) DO UPDATE SET text = excluded.text`,
			id.String(), text)
		if err != nil {
			return err
		}
	}
	return q.syncSearch(ctx, id)
}

func (q *Queries) GetFileText(ctx context.Context, id uuid.UUID) (string, error) {
	var text string
	err := q.db.QueryRowContext(ctx, `SELECT text FROM file_texts WHERE entity_id = ? AND `+q.seesID("entity_id"), id.String()).Scan(&text)
	if isNoRows(err) {
		return "", nil
	}
	return text, err
}

func (q *Queries) FileByHash(ctx context.Context, hash string) (uuid.UUID, bool, error) {
	return q.fileByHash(ctx, hash, ``)
}

func (q *Queries) FileByHashIn(ctx context.Context, hash string, folderID *uuid.UUID) (uuid.UUID, bool, error) {
	if folderID == nil {
		return q.fileByHash(ctx, hash, ` AND e.parent_id IS NULL`)
	}
	return q.fileByHash(ctx, hash, ` AND e.parent_id = ?`, folderID.String())
}

func (q *Queries) fileByHash(ctx context.Context, hash, cond string, args ...any) (uuid.UUID, bool, error) {
	found, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT e.id FROM entities e WHERE e.type = 'file' AND e.deleted_at IS NULL AND json_extract(e.metadata, '$.sha256') = ?`+cond+
			` AND `+q.sees("e")+` LIMIT 1`, append([]any{hash}, args...)...))
	if err != nil || len(found) == 0 {
		return uuid.Nil, false, err
	}
	return found[0], true, nil
}

func (q *Queries) BuiltinFolder(ctx context.Context, name domain.BuiltinFolder) (*domain.Entity, error) {
	found, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM entities WHERE type = 'file_folder' AND deleted_at IS NULL AND json_extract(metadata, '$.builtin') = ? LIMIT 1`, name))
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return q.GetEntity(ctx, found[0], false)
}

func (q *Admin) UnreadFiles(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM entities INDEXED BY idx_entities_file_unread WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.indexed') IS NULL
		 AND (json_extract(metadata, '$.index_after') IS NULL OR json_extract(metadata, '$.index_after') <= ?)
		 ORDER BY json_extract(metadata, '$.index_after') LIMIT ?`, domain.Timestamp(now), limit))
}
