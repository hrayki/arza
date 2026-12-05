package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type FileLink struct {
	Kind      string
	EntityID  *uuid.UUID
	Name      string
	MaxBytes  int64
	Actor     domain.Actor
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
}

func (q *Queries) InsertFileLink(ctx context.Context, hash []byte, l FileLink) error {
	var eid any
	if l.EntityID != nil {
		eid = l.EntityID.String()
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO file_links (token_hash, kind, entity_id, name, max_bytes, actor_kind, actor_id, actor_label, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		hash, l.Kind, eid, l.Name, l.MaxBytes, string(l.Actor.Kind), l.Actor.ID, l.Actor.Label,
		formatTime(l.CreatedAt), formatTime(l.ExpiresAt))
	return err
}

func (q *Queries) GetFileLink(ctx context.Context, hash []byte) (*FileLink, error) {
	var kind, name, actorKind, actorID, actorLabel, created, expires string
	var eid, used sql.NullString
	var l FileLink
	err := q.db.QueryRowContext(ctx,
		`SELECT kind, entity_id, name, max_bytes, actor_kind, actor_id, actor_label, created_at, expires_at, used_at
		 FROM file_links WHERE token_hash = ?`, hash).
		Scan(&kind, &eid, &name, &l.MaxBytes, &actorKind, &actorID, &actorLabel, &created, &expires, &used)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	l.Kind, l.Name = kind, name
	l.Actor = domain.Actor{Kind: domain.ActorKind(actorKind), ID: actorID, Label: actorLabel}
	l.CreatedAt, l.ExpiresAt, l.UsedAt = parseTime(created), parseTime(expires), parseOptTime(used)
	if eid.Valid && eid.String != "" {
		id, err := uuid.Parse(eid.String)
		if err == nil {
			l.EntityID = &id
		}
	}
	return &l, nil
}

func (q *Queries) ClaimFileLink(ctx context.Context, hash []byte, now time.Time) (bool, error) {
	res, err := q.db.ExecContext(ctx,
		`UPDATE file_links SET used_at = ? WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`,
		formatTime(now), hash, formatTime(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (q *Queries) ReleaseFileLink(ctx context.Context, hash []byte) error {
	_, err := q.db.ExecContext(ctx, `UPDATE file_links SET used_at = NULL WHERE token_hash = ?`, hash)
	return err
}

func (q *Queries) SetFileContent(ctx context.Context, id uuid.UUID, md map[string]any, version int) error {
	res, err := q.db.ExecContext(ctx,
		`UPDATE entities SET metadata = ?, version = version + 1, updated_at = ? WHERE id = ? AND version = ? AND deleted_at IS NULL`,
		mustJSON(md), formatTime(time.Now().UTC()), id.String(), version)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var cur int
		if err := q.db.QueryRowContext(ctx, `SELECT version FROM entities WHERE id = ? AND deleted_at IS NULL`, id.String()).Scan(&cur); err != nil {
			if isNoRows(err) {
				return domain.ErrNotFound
			}
			return err
		}
		return &domain.ConflictError{Current: cur}
	}
	_, err = q.db.ExecContext(ctx, `DELETE FROM file_texts WHERE entity_id = ?`, id.String())
	if err != nil {
		return err
	}
	return q.SyncFTS(ctx, id)
}

func (q *Queries) APITokenScope(ctx context.Context, id string) (string, error) {
	var scope string
	err := q.db.QueryRowContext(ctx, `SELECT scope FROM api_tokens WHERE id = ? AND revoked_at IS NULL`, id).Scan(&scope)
	if isNoRows(err) {
		return "", domain.ErrNotFound
	}
	return scope, err
}
