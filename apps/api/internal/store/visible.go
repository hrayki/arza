package store

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const idsPerQuery = 500

func lockedAbove(id string) string {
	return `EXISTS (
		WITH RECURSIVE above(id, parent_id, locked) AS (
			SELECT a.id, a.parent_id, a.locked FROM entities a WHERE a.id = ` + id + `
			UNION
			SELECT a.id, a.parent_id, a.locked FROM above JOIN entities a ON a.id = above.parent_id
		) SELECT 1 FROM above WHERE locked = 1)`
}

const lockedParents = `SELECT h.id FROM (SELECT DISTINCT parent_id AS id FROM entities WHERE parent_id IS NOT NULL) h WHERE `

func open(e, parentLocked string) string {
	return `(` + e + `.locked = 0 AND (` + e + `.parent_id IS NULL OR NOT ` + parentLocked + `)
		AND (` + e + `.type <> 'track' OR NOT ` + lockedAbove(`json_extract(`+e+`.properties, '$.file')`) + `))`
}

func isOpen(e string) string { return open(e, lockedAbove(e+`.parent_id`)) }

func (q *Queries) sees(e string) string {
	if q.who.SeesLocked() {
		return "1"
	}
	return isOpen(e)
}

func (q *Queries) seesInScan(e string) string {
	if q.who.SeesLocked() {
		return "1"
	}
	return open(e, e+`.parent_id IN (`+lockedParents+lockedAbove("h.id")+`)`)
}

func (q *Queries) seesID(id string) string {
	if q.who.SeesLocked() {
		return "1"
	}
	return `EXISTS (SELECT 1 FROM entities r WHERE r.id = ` + id + ` AND ` + isOpen("r") + `)`
}

func (q *Queries) visible(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(ids))
	for chunk := range slices.Chunk(ids, idsPerQuery) {
		ph, args := idArgs(chunk)
		found, err := scanIDs(q.db.QueryContext(ctx, `SELECT e.id FROM entities e WHERE e.id IN (`+ph+`) AND `+q.sees("e"), args...))
		if err != nil {
			return nil, err
		}
		for _, id := range found {
			out[id] = true
		}
	}
	return out, nil
}

func (q *Tx) reach(ctx context.Context, ids ...uuid.UUID) error {
	if q.who.SeesLocked() || len(ids) == 0 {
		return nil
	}
	seen, err := q.visible(ctx, ids)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if !seen[id] {
			return domain.ErrNotFound
		}
	}
	return nil
}

func refID(v any) (uuid.UUID, bool) {
	s, _ := v.(string)
	id, err := uuid.Parse(s)
	return id, err == nil
}

func (q *Queries) hiddenRefs(ctx context.Context, items int, at func(i int) (string, map[string]any)) (func(i int) []string, error) {
	none := func(int) []string { return nil }
	if q.who.SeesLocked() {
		return none, nil
	}
	var ids []uuid.UUID
	asked := map[uuid.UUID]bool{}
	for i := range items {
		typ, props := at(i)
		for _, f := range domain.RefFields(typ) {
			if id, ok := refID(props[f.Key]); ok && !asked[id] {
				asked[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return none, nil
	}
	seen, err := q.visible(ctx, ids)
	if err != nil {
		return nil, err
	}
	return func(i int) []string {
		var keys []string
		typ, props := at(i)
		for _, f := range domain.RefFields(typ) {
			if id, ok := refID(props[f.Key]); ok && !seen[id] {
				keys = append(keys, f.Key)
			}
		}
		return keys
	}, nil
}

func (q *Queries) withoutHiddenRefs(ctx context.Context, items []domain.EntitySummary) ([]domain.EntitySummary, error) {
	hidden, err := q.hiddenRefs(ctx, len(items), func(i int) (string, map[string]any) { return items[i].Type, items[i].Properties })
	if err != nil {
		return nil, err
	}
	for i := range items {
		for _, key := range hidden(i) {
			delete(items[i].Properties, key)
		}
	}
	return items, nil
}
