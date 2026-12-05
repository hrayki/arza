package store

import (
	"context"
	"database/sql"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const searchColumns = `e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at`

func searchFilter(types []string, excludeLocked bool) (cte, cond string, args []any) {
	if len(types) > 0 {
		cond = ` AND e.type IN (?` + strings.Repeat(",?", len(types)-1) + `)`
		for _, t := range types {
			args = append(args, t)
		}
	}
	if excludeLocked {
		cte = lockedTreeCTE
		cond += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	return cte, cond, args
}

func (q *Queries) SearchEntities(ctx context.Context, query string, types []string, excludeLocked bool, limit int) ([]domain.EntitySummary, error) {
	if limit <= 0 {
		limit = 30
	}
	limit = min(limit, 100)
	ftsQuery := sanitizeFTS(query)
	if ftsQuery == "" {
		return []domain.EntitySummary{}, nil
	}
	cte, cond, filterArgs := searchFilter(types, excludeLocked)
	args := append([]any{ftsQuery}, filterArgs...)
	args = append(args, strings.TrimSpace(query), "title : ("+ftsQuery+")", "people : ("+ftsQuery+")", limit)
	rows, err := q.db.QueryContext(ctx, cte+
		`SELECT `+searchColumns+`,
		        CASE WHEN e.type IN ('file', 'article') AND COALESCE(e.body, '') = ''
		             THEN snippet(entities_fts, 4, '[', ']', '...', 18)
		             ELSE snippet(entities_fts, 3, '[', ']', '...', 18) END
		 FROM entities_fts f
		 JOIN entities e ON e.id = f.entity_id
		 WHERE entities_fts MATCH ? AND e.deleted_at IS NULL`+cond+`
		 ORDER BY CASE
		     WHEN e.title = ? COLLATE NOCASE THEN 0
		     WHEN f.entity_id IN (SELECT entity_id FROM entities_fts WHERE entities_fts MATCH ?) THEN 1
		     WHEN f.entity_id IN (SELECT entity_id FROM entities_fts WHERE entities_fts MATCH ?) THEN 2
		     ELSE 3 END,
		   bm25(entities_fts, 0.0, 10.0, 5.0, 2.0, 1.0)
		 LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	out := []domain.EntitySummary{}
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var snip string
		e, err := scanSearchRow(rows, &snip)
		if err != nil {
			rows.Close()
			return nil, err
		}
		e.Snippet = snip
		seen[e.ID] = true
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	phrase := strings.ReplaceAll(strings.TrimSpace(query), `"`, "")
	if len(out) < limit && len([]rune(phrase)) >= 3 {
		tArgs := append([]any{`"` + phrase + `"`}, filterArgs...)
		tArgs = append(tArgs, limit)
		tRows, err := q.db.QueryContext(ctx, cte+
			`SELECT `+searchColumns+` FROM entities_trgm t JOIN entities e ON e.id = t.entity_id
			 WHERE entities_trgm MATCH ? AND e.deleted_at IS NULL`+cond+` LIMIT ?`, tArgs...)
		if err != nil {
			return nil, err
		}
		for tRows.Next() && len(out) < limit {
			e, err := scanSearchRow(tRows)
			if err != nil {
				tRows.Close()
				return nil, err
			}
			if !seen[e.ID] {
				seen[e.ID] = true
				out = append(out, e)
			}
		}
		tRows.Close()
	}
	if len(out) > 0 {
		return out, nil
	}
	return q.fuzzySearch(ctx, query, cte, cond, filterArgs, limit)
}

func scanSearchRow(rows *sql.Rows, extra ...any) (domain.EntitySummary, error) {
	var idStr, typ, title, propsJSON, mdJSON, updated string
	var parentStr sql.NullString
	var locked int
	dest := append([]any{&idStr, &typ, &title, &parentStr, &propsJSON, &mdJSON, &locked, &updated}, extra...)
	if err := rows.Scan(dest...); err != nil {
		return domain.EntitySummary{}, err
	}
	id, _ := uuid.Parse(idStr)
	var pid *uuid.UUID
	if parentStr.Valid && parentStr.String != "" {
		p, _ := uuid.Parse(parentStr.String)
		pid = &p
	}
	return domain.EntitySummary{
		ID: id, Type: typ, Title: title, ParentID: pid,
		Properties: parseJSONMap(propsJSON), Metadata: parseJSONMap(mdJSON),
		Locked: locked != 0, UpdatedAt: parseTime(updated),
	}, nil
}

func (q *Queries) fuzzySearch(ctx context.Context, query, cte, cond string, filterArgs []any, limit int) ([]domain.EntitySummary, error) {
	words := searchWords(query)
	var grams []string
	seen := map[string]bool{}
	addGrams := func(w []rune) {
		for i := 0; i+3 <= len(w); i++ {
			if g := string(w[i : i+3]); !seen[g] {
				seen[g] = true
				grams = append(grams, `"`+g+`"`)
			}
		}
	}
	for _, w := range words {
		if len(w) < 3 {
			continue
		}
		addGrams(w)
		for i := 0; i+1 < len(w); i++ {
			swapped := slices.Clone(w)
			swapped[i], swapped[i+1] = swapped[i+1], swapped[i]
			addGrams(swapped)
		}
	}
	if len(grams) == 0 {
		return []domain.EntitySummary{}, nil
	}
	args := append([]any{strings.Join(grams, " OR ")}, filterArgs...)
	rows, err := q.db.QueryContext(ctx, cte+
		`SELECT `+searchColumns+`, t.people FROM entities_trgm t JOIN entities e ON e.id = t.entity_id
		 WHERE entities_trgm MATCH ? AND e.deleted_at IS NULL`+cond+`
		 ORDER BY bm25(entities_trgm) LIMIT 300`, args...)
	if err != nil {
		return nil, err
	}
	type hit struct {
		e        domain.EntitySummary
		inPeople bool
		dist     int
	}
	var hits []hit
	for rows.Next() {
		var people string
		e, err := scanSearchRow(rows, &people)
		if err != nil {
			rows.Close()
			return nil, err
		}
		if d, ok := fuzzyMatch(words, searchWords(e.Title)); ok {
			hits = append(hits, hit{e: e, dist: d})
		} else if d, ok := fuzzyMatch(words, append(searchWords(e.Title), searchWords(people)...)); ok {
			hits = append(hits, hit{e: e, dist: d, inPeople: true})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].inPeople != hits[j].inPeople {
			return !hits[i].inPeople
		}
		return hits[i].dist < hits[j].dist
	})
	out := make([]domain.EntitySummary, 0, min(len(hits), limit))
	for _, h := range hits {
		if len(out) == limit {
			break
		}
		out = append(out, h.e)
	}
	return out, nil
}

func searchWords(s string) [][]rune {
	var out [][]rune
	for _, f := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		out = append(out, []rune(f))
	}
	return out
}

func fuzzyMatch(query, target [][]rune) (int, bool) {
	total := 0
	for _, qw := range query {
		allowed := 0
		switch {
		case len(qw) >= 8:
			allowed = 2
		case len(qw) >= 4:
			allowed = 1
		}
		best := allowed + 1
		for _, tw := range target {
			d := editDistance(qw, tw)
			if len(tw) > len(qw) {
				d = min(d, editDistance(qw, tw[:len(qw)]))
			}
			best = min(best, d)
		}
		if best > allowed {
			return 0, false
		}
		total += best
	}
	return total, len(query) > 0
}

func editDistance(a, b []rune) int {
	if slices.Equal(a, b) {
		return 0
	}
	prev2 := make([]int, len(b)+1)
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				cur[j] = min(cur[j], prev2[j-2]+1)
			}
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}
