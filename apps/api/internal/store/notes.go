package store

import (
	"context"
	"database/sql"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type NoteStart struct {
	Note  domain.EntitySummary
	Start string
}

const notePinned = `COALESCE(json_extract(e.properties, '$.pinned'), 0)`

func (q *Queries) NoteStarts(ctx context.Context, folder *uuid.UUID, runes, limit, offset int) ([]NoteStart, error) {
	from, args := q.listed(domain.ListFilter{Types: []domain.Type{domain.TypeNote}, ParentID: folder})
	return q.noteStarts(ctx, from+` ORDER BY `+notePinned+` DESC, e.updated_at DESC, e.id DESC LIMIT ? OFFSET ?`, runes, append(args, limit, offset)...)
}

func (q *Queries) NotesWrittenIn(ctx context.Context, span Span, runes int) ([]NoteStart, error) {
	from, args := q.matching(entityQuery{
		types: []domain.Type{domain.TypeNote}, cond: `e.created_at >= ? AND e.created_at < ?`,
		args: []any{domain.Timestamp(span.From), domain.Timestamp(span.To)},
	})
	return q.noteStarts(ctx, from+` ORDER BY e.created_at, e.id LIMIT 50`, runes, args...)
}

func (q *Queries) CountNotes(ctx context.Context, folder *uuid.UUID) (all, pinned int, err error) {
	from, args := q.listed(domain.ListFilter{Types: []domain.Type{domain.TypeNote}, ParentID: folder})
	err = q.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(`+notePinned+`), 0)`+from, args...).Scan(&all, &pinned)
	return all, pinned, err
}

func (q *Queries) noteStarts(ctx context.Context, rest string, runes int, args ...any) ([]NoteStart, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT `+summaryColumns+`, substr(e.body, 1, ?)`+rest, append([]any{runes}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NoteStart{}
	for rows.Next() {
		var body sql.NullString
		note, err := scanSummary(rows, &body)
		if err != nil {
			return nil, err
		}
		out = append(out, NoteStart{Note: note, Start: strings.ToValidUTF8(body.String, "")})
	}
	return out, rows.Err()
}
