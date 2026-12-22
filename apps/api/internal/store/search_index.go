package store

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Tx) syncSearch(ctx context.Context, id uuid.UUID) error {
	typ, err := q.syncOne(ctx, id, false)
	if err != nil {
		return err
	}
	var named []uuid.UUID
	switch typ {
	case domain.TypeSeries:
		named, err = scanIDs(q.db.QueryContext(ctx, `SELECT target_id FROM relations WHERE source_id = ? AND type = ?`, id.String(), domain.RelationInSeries))
	case domain.TypeArtist, domain.TypeAlbum:
		named, err = scanIDs(q.db.QueryContext(ctx,
			`SELECT id FROM entities WHERE type IN ('track', 'album') AND deleted_at IS NULL
			 AND (json_extract(properties, '$.artist') = ?1 OR json_extract(properties, '$.album') = ?1)`, id.String()))
	}
	if err != nil {
		return err
	}
	for _, other := range named {
		if _, err := q.syncOne(ctx, other, false); err != nil {
			return err
		}
	}
	return nil
}

func (q *Tx) syncOne(ctx context.Context, id uuid.UUID, evenIfSame bool) (domain.Type, error) {
	var typ domain.Type
	var title, people, body, text string
	var live bool
	var row sql.NullInt64
	err := q.db.QueryRowContext(ctx,
		`SELECT e.type, e.title, `+db.FTSPeople+`, COALESCE(e.body, ''), COALESCE(ft.text, ''), e.deleted_at IS NULL, s.id
		 FROM entities e LEFT JOIN file_texts ft ON ft.entity_id = e.id LEFT JOIN search_rows s ON s.entity_id = e.id
		 WHERE e.id = ?`, id.String()).Scan(&typ, &title, &people, &body, &text, &live, &row)
	if isNoRows(err) {
		return "", nil
	}
	if err != nil || (!live && !row.Valid) {
		return typ, err
	}
	if !live {
		return typ, q.dropSearchRow(ctx, row.Int64)
	}
	if row.Valid && !evenIfSame {
		var same bool
		if err := q.db.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM entities_fts WHERE rowid = ? AND title = ? AND people = ? AND body = ? AND doc_text = ?)`,
			row.Int64, title, people, body, text).Scan(&same); err != nil || same {
			return typ, err
		}
	}
	if !row.Valid {
		if err := q.db.QueryRowContext(ctx, `INSERT INTO search_rows (entity_id) VALUES (?) RETURNING id`, id.String()).Scan(&row.Int64); err != nil {
			return typ, err
		}
	}
	if _, err := q.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO entities_fts (rowid, entity_id, title, people, body, doc_text) VALUES (?, ?, ?, ?, ?, ?)`,
		row.Int64, id.String(), title, people, body, text); err != nil {
		return typ, err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO entities_trgm (rowid, entity_id, title, people) VALUES (?, ?, ?, ?)`, row.Int64, id.String(), title, people)
	return typ, err
}

func (q *Tx) dropSearchRow(ctx context.Context, row int64) error {
	for _, stmt := range []string{
		`DELETE FROM entities_fts WHERE rowid = ?`, `DELETE FROM entities_trgm WHERE rowid = ?`, `DELETE FROM search_rows WHERE id = ?`,
	} {
		if _, err := q.db.ExecContext(ctx, stmt, row); err != nil {
			return err
		}
	}
	return nil
}

func (q *Admin) RepairSearch(ctx context.Context, after uuid.UUID, atMost int) (last uuid.UUID, repaired int, err error) {
	batch, err := scanIDs(q.db.QueryContext(ctx, `SELECT id FROM entities WHERE id > ? ORDER BY id LIMIT ?`, after.String(), atMost))
	if err != nil || len(batch) == 0 {
		return uuid.Nil, 0, err
	}
	last = batch[len(batch)-1]
	wrong, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT e.id FROM entities e LEFT JOIN file_texts ft ON ft.entity_id = e.id LEFT JOIN search_rows s ON s.entity_id = e.id
		 LEFT JOIN entities_fts f ON f.rowid = s.id LEFT JOIN entities_trgm t ON t.rowid = s.id
		 WHERE e.id > ? AND e.id <= ? AND CASE WHEN e.deleted_at IS NOT NULL THEN s.id IS NOT NULL ELSE
			f.entity_id IS NOT e.id OR f.title IS NOT e.title OR f.people IS NOT `+db.FTSPeople+`
			OR f.body IS NOT COALESCE(e.body, '') OR f.doc_text IS NOT COALESCE(ft.text, '')
			OR t.entity_id IS NOT e.id OR t.title IS NOT f.title OR t.people IS NOT f.people END`, after.String(), last.String()))
	if err != nil {
		return last, 0, err
	}
	for _, id := range wrong {
		if _, err := q.syncOne(ctx, id, true); err != nil {
			return last, 0, err
		}
	}
	return last, len(wrong), nil
}

func (q *Admin) DropStraySearchRows(ctx context.Context) (int, error) {
	dropped := 0
	for _, stmt := range []string{
		`DELETE FROM entities_fts WHERE rowid IN (SELECT rowid FROM entities_fts EXCEPT SELECT id FROM search_rows)`,
		`DELETE FROM entities_trgm WHERE rowid IN (SELECT rowid FROM entities_trgm EXCEPT SELECT id FROM search_rows)`,
	} {
		res, err := q.db.ExecContext(ctx, stmt)
		if err != nil {
			return dropped, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return dropped, err
		}
		dropped += int(n)
	}
	return dropped, nil
}
