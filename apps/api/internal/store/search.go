package store

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Queries) SearchEntities(ctx context.Context, query string, types []domain.Type, kind domain.FileKind, limit int) ([]domain.EntitySummary, error) {
	if limit <= 0 {
		limit = 30
	}
	limit = min(limit, 200)
	ftsQuery := sanitizeFTS(query)
	if ftsQuery == "" {
		return []domain.EntitySummary{}, nil
	}
	cond, filterArgs := amongTypes(types)
	if kind != "" {
		cond, filterArgs = cond+` AND json_extract(e.metadata, '$.kind') = ?`, append(filterArgs, kind)
	}
	cond += ` AND ` + q.seesInScan("e")
	args := append([]any{strings.TrimSpace(query), "title : (" + ftsQuery + ")", "people : (" + ftsQuery + ")", ftsQuery}, filterArgs...)
	rows, err := q.db.QueryContext(ctx,
		`WITH best AS MATERIALIZED (
			SELECT f.rowid AS id, bm25(entities_fts, 0.0, 10.0, 5.0, 2.0, 1.0) AS rank, CASE
				WHEN e.title = ? COLLATE NOCASE THEN 0
				WHEN f.rowid IN (SELECT rowid FROM entities_fts WHERE entities_fts MATCH ?) THEN 1
				WHEN f.rowid IN (SELECT rowid FROM entities_fts WHERE entities_fts MATCH ?) THEN 2
				ELSE 3 END AS tier
			FROM entities_fts f JOIN search_rows s ON s.id = f.rowid JOIN entities e ON e.id = s.entity_id
			WHERE entities_fts MATCH ? AND e.deleted_at IS NULL`+cond+` ORDER BY tier, rank LIMIT ?)
		 SELECT `+summaryColumns+`, CASE WHEN e.type IN ('file', 'article') AND COALESCE(e.body, '') = ''
			THEN snippet(entities_fts, 4, '⟦', '⟧', '...', 18) ELSE snippet(entities_fts, 3, '⟦', '⟧', '...', 18) END
		 FROM entities_fts f CROSS JOIN best ON best.id = +f.rowid JOIN entities e ON e.id = f.entity_id
		 WHERE entities_fts MATCH ? ORDER BY best.tier, best.rank`, append(args, limit, ftsQuery)...)
	if err != nil {
		return nil, err
	}
	out := []domain.EntitySummary{}
	seen := map[uuid.UUID]bool{}
	for rows.Next() {
		var snip string
		e, err := scanSummary(rows, &snip)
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
		tRows, err := q.db.QueryContext(ctx,
			`SELECT `+summaryColumns+` FROM entities_trgm t JOIN entities e ON e.id = t.entity_id
			 WHERE entities_trgm MATCH ? AND e.deleted_at IS NULL`+cond+` LIMIT ?`, tArgs...)
		if err != nil {
			return nil, err
		}
		for tRows.Next() && len(out) < limit {
			e, err := scanSummary(tRows)
			if err != nil {
				tRows.Close()
				return nil, err
			}
			if !seen[e.ID] {
				seen[e.ID] = true
				out = append(out, e)
			}
		}
		if err := errors.Join(tRows.Err(), tRows.Close()); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		if out, err = q.fuzzySearch(ctx, query, cond, filterArgs, limit); err != nil {
			return nil, err
		}
	}
	return q.withoutHiddenRefs(ctx, out)
}

func (q *Queries) fuzzySearch(ctx context.Context, query, cond string, filterArgs []any, limit int) ([]domain.EntitySummary, error) {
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
	rows, err := q.db.QueryContext(ctx,
		`SELECT `+summaryColumns+`, t.people FROM entities_trgm t JOIN entities e ON e.id = t.entity_id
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
		e, err := scanSummary(rows, &people)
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

func sanitizeFTS(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	parts := make([]string, 0, len(fields))
	for _, f := range fields {
		clean := strings.ReplaceAll(f, `"`, "")
		if clean == "" {
			continue
		}
		parts = append(parts, "\""+clean+"\"*")
	}
	return strings.Join(parts, " ")
}
