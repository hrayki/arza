package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const summaryColumns = `e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.version, e.created_at, e.updated_at`

type entityQuery struct {
	types   []domain.Type
	cond    string
	args    []any
	orderBy string
	limit   int
	offset  int
}

func (q *Queries) matching(eq entityQuery) (string, []any) {
	from, args := ofTypes(eq.types)
	if eq.cond != "" {
		from += ` AND (` + eq.cond + `)`
		args = append(args, eq.args...)
	}
	return from + ` AND ` + q.sees("e"), args
}

func (q *Queries) countEntities(ctx context.Context, eq entityQuery) (n int, err error) {
	from, args := q.matching(eq)
	err = q.db.QueryRowContext(ctx, `SELECT COUNT(*)`+from, args...).Scan(&n)
	return n, err
}

func (q *Queries) queryEntities(ctx context.Context, eq entityQuery) ([]domain.EntitySummary, error) {
	from, args := q.matching(eq)
	query := `SELECT ` + summaryColumns + from
	if eq.orderBy != "" {
		query += ` ORDER BY ` + eq.orderBy
	} else {
		query += ` ORDER BY e.updated_at DESC, e.id DESC`
	}
	if eq.limit > 0 {
		query += ` LIMIT ? OFFSET ?`
		args = append(args, eq.limit, eq.offset)
	}
	return q.scanSummaries(ctx, query, args...)
}

func ofTypes(types []domain.Type) (string, []any) {
	if len(types) == 0 {
		return ` FROM entities e WHERE e.deleted_at IS NULL`, nil
	}
	only, args := amongTypes(types)
	return ` FROM entities e INDEXED BY idx_entities_type WHERE e.deleted_at IS NULL` + only, args
}

func amongTypes(types []domain.Type) (string, []any) {
	if len(types) == 0 {
		return ``, nil
	}
	args := make([]any, len(types))
	for i, t := range types {
		args[i] = t
	}
	return ` AND e.type IN (?` + strings.Repeat(",?", len(types)-1) + `)`, args
}

func (q *Queries) AllOfTypes(ctx context.Context, types ...domain.Type) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{types: types})
}

func (q *Queries) SummariesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.EntitySummary, error) {
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	list, err := q.scanSummaries(ctx, `SELECT `+summaryColumns+` FROM entities e WHERE e.id IN (SELECT value FROM json_each(?)) AND e.deleted_at IS NULL AND `+q.sees("e"), in)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.EntitySummary, len(list))
	for _, it := range list {
		out[it.ID] = it
	}
	return out, nil
}

func (q *Queries) ScheduleCandidates(ctx context.Context, from, to string, days Span) ([]domain.EntitySummary, error) {
	first, last := domain.Timestamp(days.From), domain.Timestamp(days.To)
	return q.queryEntities(ctx, entityQuery{
		types: []domain.Type{domain.TypeEvent, domain.TypeTask},
		cond: `CASE WHEN e.type = 'event' THEN
				COALESCE(json_extract(e.properties, '$.start'), json_extract(e.properties, '$.start_date')) <= ?
				AND (json_extract(e.properties, '$.repeat') IS NOT NULL OR COALESCE(json_extract(e.properties, '$.end'), json_extract(e.properties, '$.end_date'), json_extract(e.properties, '$.start')) >= ?)
			ELSE json_extract(e.properties, '$.due_date') BETWEEN ? AND ?
				OR (COALESCE(json_extract(e.properties, '$.done'), 0) != 1 AND COALESCE(json_extract(e.properties, '$.due_date'), '') < ?) END`,
		args: []any{last, first, from, to, from},
	})
}

func (q *Queries) OpenTasksDueSince(ctx context.Context, since string) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types: []domain.Type{domain.TypeTask},
		cond: `COALESCE(json_extract(e.properties, '$.done'), 0) != 1
			AND COALESCE(json_extract(e.properties, '$.due_time'), '') != ''
			AND json_extract(e.properties, '$.due_date') >= ?`,
		args: []any{since},
	})
}

func (q *Queries) EventsWithReminders(ctx context.Context, since string) ([]domain.EntitySummary, error) {
	return q.scanSummaries(ctx, `SELECT `+summaryColumns+` FROM entities e INDEXED BY idx_entities_reminding
		WHERE e.type = 'event' AND e.deleted_at IS NULL AND json_extract(e.properties, '$.remind_minutes_before') IS NOT NULL
		AND CASE WHEN json_extract(e.properties, '$.repeat') IS NULL THEN COALESCE(json_extract(e.properties, '$.start'), json_extract(e.properties, '$.start_date'))
			ELSE COALESCE(json_extract(e.properties, '$.repeat_until'), '9999') END >= ?
		AND `+q.sees("e"), since)
}

const openTaskOrder = `COALESCE(json_extract(e.properties, '$.due_date'), '') = '', COALESCE(json_extract(e.properties, '$.due_date'), ''),
	COALESCE(json_extract(e.properties, '$.due_time'), '') = '', COALESCE(json_extract(e.properties, '$.due_time'), ''),
	CASE json_extract(e.properties, '$.priority') WHEN 'high' THEN 0 WHEN 'medium' THEN 1 WHEN 'low' THEN 2 ELSE 3 END,
	e.updated_at DESC, e.id`

type TaskFilter struct {
	Done  bool
	When  domain.TaskWhen
	Today string
}

func (f TaskFilter) query() entityQuery {
	eq := entityQuery{
		types:   []domain.Type{domain.TypeTask},
		cond:    `COALESCE(json_extract(e.properties, '$.done'), 0) != 1`,
		orderBy: openTaskOrder,
	}
	if f.Done {
		eq.cond, eq.orderBy = `json_extract(e.properties, '$.done') = 1`, `COALESCE(json_extract(e.properties, '$.completed_at'), '') DESC, e.id`
	}
	const due = `COALESCE(json_extract(e.properties, '$.due_date'), '')`
	switch f.When {
	case domain.TaskOverdue:
		eq.cond += ` AND ` + due + ` != '' AND ` + due + ` < ?`
		eq.args = []any{f.Today}
		if !f.Done {
			eq.orderBy = due + ` DESC, COALESCE(json_extract(e.properties, '$.due_time'), '') DESC, e.id`
		}
	case domain.TaskPlanned:
		eq.cond += ` AND ` + due + ` >= ?`
		eq.args = []any{f.Today}
	case domain.TaskSomeday:
		eq.cond += ` AND ` + due + ` = ''`
	}
	return eq
}

func (q *Queries) Tasks(ctx context.Context, f TaskFilter, limit, offset int) ([]domain.EntitySummary, error) {
	eq := f.query()
	eq.limit, eq.offset = limit, offset
	return q.queryEntities(ctx, eq)
}

func (q *Queries) CountTasks(ctx context.Context, f TaskFilter) (int, error) {
	return q.countEntities(ctx, f.query())
}

func (q *Queries) TasksCompletedIn(ctx context.Context, span Span, atMost int) ([]domain.EntitySummary, error) {
	const completed = `json_extract(e.properties, '$.completed_at')`
	return q.queryEntities(ctx, entityQuery{
		types:   []domain.Type{domain.TypeTask},
		cond:    `json_extract(e.properties, '$.done') = 1 AND ` + completed + ` >= ? AND ` + completed + ` < ?`,
		args:    []any{span.From.UTC().Format(time.RFC3339), span.To.UTC().Format(time.RFC3339)},
		orderBy: completed + `, e.id`, limit: atMost,
	})
}

func (q *Queries) TitlesFinishedOn(ctx context.Context, day domain.Date) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types:   domain.TitleTypes,
		cond:    `json_extract(e.properties, '$.finished_on') = ?`,
		args:    []any{string(day)},
		orderBy: `e.updated_at, e.id`,
	})
}

func (q *Queries) ListBacklinks(ctx context.Context, targetID uuid.UUID) ([]domain.EntitySummary, error) {
	link := "arza:" + targetID.String()
	return q.queryEntities(ctx, entityQuery{
		cond: `e.id != ? AND e.id IN (SELECT entity_id FROM entities_fts WHERE entities_fts MATCH ?) AND instr(e.body, ?) > 0`,
		args: []any{targetID.String(), "body : \"" + strings.NewReplacer(":", " ", "-", " ").Replace(link) + "\"", link},
	})
}

func (q *Queries) ListTrash(ctx context.Context, types []domain.Type, limit, offset int) ([]domain.EntitySummary, error) {
	if limit <= 0 {
		limit = 50
	}
	in, err := jsonList(types)
	if err != nil {
		return nil, err
	}
	return q.scanSummaries(ctx, `SELECT `+summaryColumns+` FROM entities e WHERE e.deleted_at IS NOT NULL
		AND (json_array_length(?1) = 0 OR e.type IN (SELECT value FROM json_each(?1))) AND `+q.sees("e")+`
		ORDER BY e.deleted_at DESC, e.id DESC LIMIT ?2 OFFSET ?3`, in, min(limit, 200), max(0, offset))
}

func (q *Queries) PinnedNotes(ctx context.Context) ([]domain.Entity, error) {
	return q.entities(ctx, `SELECT `+entityColumns+` FROM entities e INDEXED BY idx_entities_type WHERE e.type = 'note' AND e.deleted_at IS NULL
		AND json_extract(e.properties, '$.pinned') = 1 AND `+q.sees("e")+` ORDER BY e.updated_at DESC, e.id DESC LIMIT 100`)
}

func (q *Queries) EntitiesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.Entity, error) {
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	list, err := q.entities(ctx, `SELECT `+entityColumns+` FROM entities e WHERE e.id IN (SELECT value FROM json_each(?)) AND `+q.sees("e"), in)
	if err != nil {
		return nil, err
	}
	hidden, err := q.hiddenRefs(ctx, len(list), func(i int) (domain.Type, map[string]any) { return list[i].Type, list[i].Properties })
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]domain.Entity, len(list))
	for i, e := range list {
		for _, key := range hidden(i) {
			e.Withhold(key)
		}
		out[e.ID] = e
	}
	return out, nil
}

func (q *Queries) entities(ctx context.Context, query string, args ...any) ([]domain.Entity, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Entity{}
	for rows.Next() {
		e, err := scanEntity(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

func (q *Queries) ChildEpisodes(ctx context.Context, parentID uuid.UUID) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{cond: `e.parent_id = ? AND e.type = 'episode'`, args: []any{parentID.String()}, orderBy: episodeOrder})
}

const episodeOrder = `COALESCE(json_extract(e.properties, '$.season'), 0), COALESCE(json_extract(e.properties, '$.number'), 0), e.created_at`

func (q *Queries) CountShows(ctx context.Context, today string) ([]domain.ShowCount, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT e.parent_id,
			SUM(COALESCE(json_extract(e.metadata, '$.aired'), '') BETWEEN '0' AND ?), SUM(COALESCE(json_extract(e.properties, '$.done'), 0))
		FROM entities s JOIN entities e ON e.parent_id = s.id
		WHERE s.type = 'show' AND s.deleted_at IS NULL AND e.type = 'episode' AND e.deleted_at IS NULL
			AND json_extract(e.properties, '$.season') > 0 AND `+q.sees("e")+`
		GROUP BY e.parent_id`, today)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ShowCount{}
	for rows.Next() {
		var c domain.ShowCount
		if err := rows.Scan(&c.ID, &c.Aired, &c.Watched); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type Progress struct {
	Total, Watched int
	Next           *uuid.UUID
	Out            []uuid.UUID
}

func (q *Queries) ProgressOf(ctx context.Context, parents []uuid.UUID, today string) (map[uuid.UUID]Progress, error) {
	in, err := jsonList(parents)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT e.parent_id, e.id, COALESCE(json_extract(e.properties, '$.done'), 0),
			COALESCE(json_extract(e.metadata, '$.aired'), '') <= ?
		FROM entities e INDEXED BY idx_entities_episodes WHERE e.parent_id IN (SELECT value FROM json_each(?)) AND e.type = 'episode' AND e.deleted_at IS NULL AND `+q.sees("e")+`
		ORDER BY e.parent_id, `+episodeOrder, today, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]Progress{}
	for rows.Next() {
		var parent, id uuid.UUID
		var done, isOut bool
		if err := rows.Scan(&parent, &id, &done, &isOut); err != nil {
			return nil, err
		}
		p := out[parent]
		p.Total++
		switch {
		case done:
			p.Watched++
		case p.Next == nil:
			p.Next = &id
		}
		if !done && isOut && len(p.Out) < 2 {
			p.Out = append(p.Out, id)
		}
		out[parent] = p
	}
	return out, rows.Err()
}
