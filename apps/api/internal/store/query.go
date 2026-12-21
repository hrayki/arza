package store

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const lockedTreeCTE = `WITH RECURSIVE locked_tree(id) AS (
	SELECT id FROM entities WHERE locked = 1 AND deleted_at IS NULL
	UNION
	SELECT e.id FROM entities e JOIN locked_tree lt ON e.parent_id = lt.id WHERE e.deleted_at IS NULL
) `

type entityQuery struct {
	types         []string
	excludeLocked bool
	cond          string
	args          []any
	orderBy       string
	limit         int
}

func (q *Queries) queryEntities(ctx context.Context, eq entityQuery) ([]domain.EntitySummary, error) {
	query, args := "", []any{}
	if eq.excludeLocked {
		query = lockedTreeCTE
	}
	query += `SELECT e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at FROM entities e WHERE e.deleted_at IS NULL`
	if len(eq.types) > 0 {
		query += ` AND e.type IN (?` + strings.Repeat(",?", len(eq.types)-1) + `)`
		for _, t := range eq.types {
			args = append(args, t)
		}
	}
	if eq.excludeLocked {
		query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	if eq.cond != "" {
		query += ` AND (` + eq.cond + `)`
		args = append(args, eq.args...)
	}
	if eq.orderBy != "" {
		query += ` ORDER BY ` + eq.orderBy
	} else {
		query += ` ORDER BY e.updated_at DESC, e.id DESC`
	}
	if eq.limit > 0 {
		query += ` LIMIT ?`
		args = append(args, eq.limit)
	}
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return q.scanSummaries(ctx, rows, false, nil)
}

func (q *Queries) AllOfTypes(ctx context.Context, excludeLocked bool, types ...string) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{types: types, excludeLocked: excludeLocked})
}

func (q *Queries) SummariesOf(ctx context.Context, ids []uuid.UUID, excludeLocked bool) (map[uuid.UUID]domain.EntitySummary, error) {
	out := map[uuid.UUID]domain.EntitySummary{}
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := idArgs(ids)
	list, err := q.queryEntities(ctx, entityQuery{excludeLocked: excludeLocked, cond: `e.id IN (` + ph + `)`, args: args})
	if err != nil {
		return nil, err
	}
	for _, it := range list {
		out[it.ID] = it
	}
	return out, nil
}

func (q *Queries) ScheduleCandidates(ctx context.Context, from, to string, excludeLocked bool) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types: []string{"event", "task"}, excludeLocked: excludeLocked,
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
