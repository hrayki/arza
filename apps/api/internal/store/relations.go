package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Tx) UpsertRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType domain.RelationType, label string, pos *float64) error {
	if err := q.reach(ctx, sourceID, targetID); err != nil {
		return err
	}
	return q.putRelation(ctx, sourceID, targetID, relType, label, pos)
}

func (q *Tx) putRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType domain.RelationType, label string, pos *float64) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO relations (id, source_id, target_id, type, position, label, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(source_id, target_id, type) DO UPDATE SET position = excluded.position, label = excluded.label`,
		domain.NewID().String(), sourceID.String(), targetID.String(), relType, pos, label, domain.Timestamp(time.Now()))
	if err != nil || relType != domain.RelationInSeries {
		return err
	}
	return q.syncSearch(ctx, targetID)
}

func (q *Tx) DeleteRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType domain.RelationType) error {
	if err := q.reach(ctx, sourceID, targetID); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx,
		`DELETE FROM relations WHERE source_id = ? AND target_id = ? AND type = ?`,
		sourceID.String(), targetID.String(), relType)
	if err != nil || relType != domain.RelationInSeries {
		return err
	}
	return q.syncSearch(ctx, targetID)
}

const relationColumns = `SELECT r.id, r.source_id, r.target_id, r.type, r.position, r.label, r.created_at`

func scanRelation(rows *sql.Rows, r *domain.Relation) error {
	var position sql.NullFloat64
	var created string
	if err := rows.Scan(&r.ID, &r.SourceID, &r.TargetID, &r.Type, &position, &r.Label, &created); err != nil {
		return err
	}
	if position.Valid {
		r.Position = &position.Float64
	}
	r.CreatedAt = parseTime(created)
	return nil
}

func (q *Queries) relations(ctx context.Context, where string, args ...any) ([]domain.Relation, error) {
	rows, err := q.db.QueryContext(ctx, relationColumns+`
		 FROM relations r JOIN entities s ON s.id = r.source_id JOIN entities t ON t.id = r.target_id
		 WHERE `+where+` AND `+q.sees("s")+` AND `+q.sees("t")+` ORDER BY COALESCE(r.position, 0), r.created_at`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Relation{}
	for rows.Next() {
		var r domain.Relation
		if err := scanRelation(rows, &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (q *Queries) GetRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType domain.RelationType) (*domain.Relation, error) {
	found, err := q.relations(ctx, `r.source_id = ? AND r.target_id = ? AND r.type = ?`, sourceID.String(), targetID.String(), relType)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return &found[0], nil
}

func (q *Queries) ListRelationsByType(ctx context.Context, relType domain.RelationType) ([]domain.Relation, error) {
	return q.relations(ctx, `r.type = ? AND s.deleted_at IS NULL AND t.deleted_at IS NULL`, relType)
}

func (q *Queries) ListRelations(ctx context.Context, entityID uuid.UUID) ([]domain.Relation, error) {
	if q.who.SeesLocked() {
		return q.relations(ctx, `(r.source_id = ? OR r.target_id = ?)`, entityID.String(), entityID.String())
	}
	return q.relations(ctx, `((r.source_id = ? AND t.deleted_at IS NULL) OR (r.target_id = ? AND s.deleted_at IS NULL))`, entityID.String(), entityID.String())
}

type Member struct {
	ID       uuid.UUID
	Title    string
	Position float64
	Label    string
	Trashed  bool
	Hidden   bool
}

func (q *Tx) Members(ctx context.Context, listID uuid.UUID, relType domain.RelationType) ([]Member, error) {
	if err := q.reach(ctx, listID); err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx,
		`SELECT m.id, m.title, COALESCE(r.position, 0), r.label, m.deleted_at IS NOT NULL, NOT `+q.sees("m")+`
		 FROM relations r JOIN entities m ON m.id = r.target_id
		 WHERE r.source_id = ? AND r.type = ? ORDER BY COALESCE(r.position, 0), r.created_at`, listID.String(), relType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Member
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.ID, &m.Title, &m.Position, &m.Label, &m.Trashed, &m.Hidden); err != nil {
			return nil, err
		}
		if m.Hidden {
			m.Title = ""
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

var errHiddenMember = errors.New("a change to a list has to keep the members its author can't see")

func (q *Tx) ReplaceMembers(ctx context.Context, listID uuid.UUID, relType domain.RelationType, members []Member) error {
	old, err := q.Members(ctx, listID, relType)
	if err != nil {
		return err
	}
	hidden, kept := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, m := range old {
		if m.Hidden {
			hidden[m.ID] = true
		}
	}
	var seen []uuid.UUID
	for _, m := range members {
		kept[m.ID] = true
		if hidden[m.ID] {
			delete(hidden, m.ID)
		} else {
			seen = append(seen, m.ID)
		}
	}
	if len(hidden) > 0 {
		return errHiddenMember
	}
	if err := q.reach(ctx, seen...); err != nil {
		return err
	}
	for _, m := range old {
		if !kept[m.ID] {
			if err := q.DeleteRelation(ctx, listID, m.ID, relType); err != nil {
				return err
			}
		}
	}
	for _, m := range members {
		if err := q.putRelation(ctx, listID, m.ID, relType, m.Label, &m.Position); err != nil {
			return err
		}
	}
	return nil
}
