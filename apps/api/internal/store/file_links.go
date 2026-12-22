package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type FileLink struct {
	Kind      domain.LinkUse
	EntityID  *uuid.UUID
	Name      string
	MaxBytes  int64
	Actor     domain.Actor
	CreatedAt time.Time
	ExpiresAt time.Time
	UsedAt    *time.Time
}

func (q *Admin) InsertFileLink(ctx context.Context, hash []byte, l FileLink) error {
	var eid any
	if l.EntityID != nil {
		eid = l.EntityID.String()
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO file_links (token_hash, kind, entity_id, name, max_bytes, actor_kind, actor_id, actor_label, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		hash, string(l.Kind), eid, l.Name, l.MaxBytes, string(l.Actor.Kind), l.Actor.ID, l.Actor.Label,
		domain.Timestamp(l.CreatedAt), domain.Timestamp(l.ExpiresAt))
	return err
}

func (q *Admin) GetFileLink(ctx context.Context, hash []byte) (*FileLink, error) {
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
	l.Kind, l.Name = domain.LinkUse(kind), name
	l.Actor = domain.Actor{Kind: domain.ActorKind(actorKind), ID: actorID, Label: actorLabel}
	l.CreatedAt, l.ExpiresAt, l.UsedAt = parseTime(created), parseTime(expires), parseOptTime(used)
	l.EntityID = parseOptID(eid)
	return &l, nil
}

func (q *Admin) ClaimFileLink(ctx context.Context, hash []byte, now time.Time) (bool, error) {
	res, err := q.db.ExecContext(ctx,
		`UPDATE file_links SET used_at = ? WHERE token_hash = ? AND used_at IS NULL AND expires_at > ?`,
		domain.Timestamp(now), hash, domain.Timestamp(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func (q *Admin) ReleaseFileLink(ctx context.Context, hash []byte) error {
	_, err := q.db.ExecContext(ctx, `UPDATE file_links SET used_at = NULL WHERE token_hash = ?`, hash)
	return err
}
