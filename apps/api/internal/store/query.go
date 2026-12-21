package store

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const summaryColumns = `e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at`

type entityQuery struct {
	types   []string
	cond    string
	args    []any
	orderBy string
	limit   int
}

func (q *Queries) queryEntities(ctx context.Context, eq entityQuery) ([]domain.EntitySummary, error) {
	query, args := `SELECT `+summaryColumns+` FROM entities e WHERE e.deleted_at IS NULL`, []any{}
	if len(eq.types) > 0 {
		cond, typeArgs := ofTypes(eq.types)
		query += cond
		args = append(args, typeArgs...)
	}
	if eq.cond != "" {
		query += ` AND (` + eq.cond + `)`
		args = append(args, eq.args...)
	}
	query += ` AND ` + q.sees("e")
	if eq.orderBy != "" {
		query += ` ORDER BY ` + eq.orderBy
	} else {
		query += ` ORDER BY e.updated_at DESC, e.id DESC`
	}
	if eq.limit > 0 {
		query += ` LIMIT ?`
		args = append(args, eq.limit)
	}
	return q.scanSummaries(ctx, query, args...)
}

func ofTypes(types []string) (string, []any) {
	if len(types) == 0 {
		return "", nil
	}
	args := make([]any, len(types))
	for i, t := range types {
		args[i] = t
	}
	return ` AND e.type IN (?` + strings.Repeat(",?", len(types)-1) + `)`, args
}

func (q *Queries) AllOfTypes(ctx context.Context, types ...string) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{types: types})
}

func (q *Queries) SummariesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.EntitySummary, error) {
	out := map[uuid.UUID]domain.EntitySummary{}
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := idArgs(ids)
	list, err := q.queryEntities(ctx, entityQuery{cond: `e.id IN (` + ph + `)`, args: args})
	if err != nil {
		return nil, err
	}
	for _, it := range list {
		out[it.ID] = it
	}
	return out, nil
}

func (q *Queries) ScheduleCandidates(ctx context.Context, from, to string) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types: []string{"event", "task"},
		cond: `e.type = 'event'
			OR COALESCE(json_extract(e.properties, '$.due_date'), '') = ''
			OR json_extract(e.properties, '$.due_date') BETWEEN ? AND ?
			OR (COALESCE(json_extract(e.properties, '$.done'), 0) != 1 AND json_extract(e.properties, '$.due_date') < ?)`,
		args: []any{from, to, from},
	})
}

func (q *Queries) OpenTasksDueSince(ctx context.Context, since string) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types: []string{"task"},
		cond: `COALESCE(json_extract(e.properties, '$.done'), 0) != 1
			AND COALESCE(json_extract(e.properties, '$.due_time'), '') != ''
			AND json_extract(e.properties, '$.due_date') >= ?`,
		args: []any{since},
	})
}
