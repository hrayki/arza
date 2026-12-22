package store

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type stored struct {
	id, parent, body, properties, metadata, source, fetchedAt any
}

func storedForm(e *domain.Entity) (stored, error) {
	row := stored{id: e.ID.String()}
	if e.ParentID != nil {
		row.parent = e.ParentID.String()
	}
	if e.Body != nil {
		row.body = *e.Body
	}
	if e.MetadataSource != nil {
		row.source = *e.MetadataSource
	}
	if e.MetadataFetchedAt != nil {
		row.fetchedAt = domain.Timestamp(*e.MetadataFetchedAt)
	}
	properties, err := objectJSON(e.StoredProperties())
	if err != nil {
		return row, err
	}
	metadata, err := objectJSON(e.Metadata)
	row.properties, row.metadata = properties, metadata
	return row, err
}

func (q *Tx) InsertEntity(ctx context.Context, e *domain.Entity) error {
	if err := q.mayStore(ctx, e); err != nil {
		return err
	}
	row, err := storedForm(e)
	if err != nil {
		return err
	}
	if err := q.insertEntity(ctx, e, row); err != nil {
		return err
	}
	return q.syncSearch(ctx, e.ID)
}

func (q *Tx) insertEntity(ctx context.Context, e *domain.Entity, row stored) error {
	now := time.Now().UTC()
	if e.CreatedAt.IsZero() {
		e.CreatedAt = now
	}
	if e.UpdatedAt.IsZero() {
		e.UpdatedAt = now
	}
	if e.Version <= 0 {
		e.Version = 1
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO entities (id, type, title, body, properties, metadata, metadata_source, metadata_fetched_at, parent_id, version, locked, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.id, e.Type, e.Title, row.body, row.properties, row.metadata, row.source, row.fetchedAt, row.parent, e.Version, e.Locked,
		domain.Timestamp(e.CreatedAt), domain.Timestamp(e.UpdatedAt), optTime(e.DeletedAt))
	return err
}

func (q *Tx) mayStore(ctx context.Context, e *domain.Entity) error {
	if e.Locked && !q.who.SeesLocked() {
		return domain.ErrForbidden
	}
	if e.ParentID != nil {
		if err := q.reach(ctx, *e.ParentID); err != nil {
			return err
		}
	}
	if q.who.SeesLocked() {
		return nil
	}
	for _, f := range domain.RefFields(e.Type) {
		id, ok := refID(e.Properties[f.Key])
		if !ok {
			continue
		}
		ph := strings.TrimSuffix(strings.Repeat("?,", len(f.Targets)), ",")
		args := []any{id.String()}
		for _, typ := range f.Targets {
			args = append(args, typ)
		}
		if err := q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entities e WHERE e.id = ? AND e.type IN (`+ph+`) AND `+q.sees("e")+`)`, args...).Scan(&ok); err != nil {
			return err
		} else if !ok {
			return domain.Invalid(f.Key, "there is no %s with this id", strings.Join(domain.Texts(f.Targets), " or "))
		}
	}
	return nil
}

const entityColumns = `e.id, e.type, e.title, e.body, e.properties, e.metadata, e.metadata_source, e.metadata_fetched_at, e.parent_id, e.version, e.locked, e.created_at, e.updated_at, e.deleted_at`

func scanEntity(row interface{ Scan(...any) error }, extra ...any) (*domain.Entity, error) {
	var e domain.Entity
	var properties, metadata, created, updated string
	var body, source, fetched, parent, deleted sql.NullString
	dest := append([]any{&e.ID, &e.Type, &e.Title, &body, &properties, &metadata, &source, &fetched, &parent, &e.Version, &e.Locked, &created, &updated, &deleted}, extra...)
	if err := row.Scan(dest...); err != nil {
		return nil, err
	}
	e.Properties, e.Metadata = parseJSONMap(properties), parseJSONMap(metadata)
	e.MetadataFetchedAt, e.ParentID, e.DeletedAt = parseOptTime(fetched), parseOptID(parent), parseOptTime(deleted)
	e.CreatedAt, e.UpdatedAt = parseTime(created), parseTime(updated)
	if body.Valid {
		e.Body = &body.String
	}
	if source.Valid {
		e.MetadataSource = &source.String
	}
	return &e, nil
}

func (q *Queries) GetEntity(ctx context.Context, id uuid.UUID, includeDeleted bool) (*domain.Entity, error) {
	query := `SELECT ` + entityColumns + ` FROM entities e WHERE e.id = ? AND ` + q.sees("e")
	if !includeDeleted {
		query += ` AND e.deleted_at IS NULL`
	}
	e, err := scanEntity(q.db.QueryRowContext(ctx, query, id.String()))
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	hidden, err := q.hiddenRefs(ctx, 1, func(int) (domain.Type, map[string]any) { return e.Type, e.Properties })
	if err != nil {
		return nil, err
	}
	for _, key := range hidden(0) {
		e.Withhold(key)
	}
	return e, nil
}

func (q *Tx) UpdateEntity(ctx context.Context, e *domain.Entity, expectedVersion *int) error {
	if err := q.mayStore(ctx, e); err != nil {
		return err
	}
	if err := q.reach(ctx, e.ID); err != nil {
		return err
	}
	row, err := storedForm(e)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if err := q.changeVersion(ctx, e.ID, expectedVersion,
		`title = ?, body = ?, properties = ?, parent_id = ?, locked = ?, updated_at = ?`,
		e.Title, row.body, row.properties, row.parent, e.Locked, domain.Timestamp(now)); err != nil {
		return err
	}
	e.Version++
	e.UpdatedAt = now
	return q.syncSearch(ctx, e.ID)
}

func (q *Tx) ChangeContent(ctx context.Context, id uuid.UUID, from string, change func(md map[string]any) error) error {
	md, err := q.metadataOf(ctx, id)
	if err != nil {
		return err
	}
	if domain.Read[domain.FileMetadata](md).Key != from {
		e, err := q.GetEntity(ctx, id, false)
		if err != nil {
			return err
		}
		return &domain.ConflictError{Current: e.Version}
	}
	if err := change(md); err != nil {
		return err
	}
	metadata, err := objectJSON(md)
	if err != nil {
		return err
	}
	if err := q.changeVersion(ctx, id, nil, `metadata = ?, updated_at = ?`, metadata, domain.Timestamp(time.Now())); err != nil {
		return err
	}
	return q.SetFileText(ctx, id, "")
}

func (q *Tx) metadataOf(ctx context.Context, id uuid.UUID) (map[string]any, error) {
	if err := q.reach(ctx, id); err != nil {
		return nil, err
	}
	var raw string
	err := q.db.QueryRowContext(ctx, `SELECT metadata FROM entities WHERE id = ?`, id.String()).Scan(&raw)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	return parseJSONMap(raw), err
}

func (q *Tx) changeVersion(ctx context.Context, id uuid.UUID, expected *int, set string, args ...any) error {
	res, err := q.db.ExecContext(ctx,
		`UPDATE entities SET `+set+`, version = version + 1 WHERE id = ? AND deleted_at IS NULL AND version = COALESCE(?, version)`,
		append(args, id.String(), expected)...)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n > 0 {
		return err
	}
	var current int
	err = q.db.QueryRowContext(ctx, `SELECT version FROM entities WHERE id = ? AND deleted_at IS NULL`, id.String()).Scan(&current)
	if isNoRows(err) {
		return domain.ErrNotFound
	}
	if err != nil {
		return err
	}
	return &domain.ConflictError{Current: current}
}

func (q *Tx) ChangeMetadata(ctx context.Context, id uuid.UUID, change func(md map[string]any) error) error {
	md, err := q.metadataOf(ctx, id)
	if err != nil {
		return err
	}
	if err := change(md); err != nil {
		return err
	}
	metadata, err := objectJSON(md)
	if err != nil {
		return err
	}
	if _, err := q.db.ExecContext(ctx, `UPDATE entities SET metadata = ? WHERE id = ?`, metadata, id.String()); err != nil {
		return err
	}
	return q.syncSearch(ctx, id)
}

func (q *Tx) FetchedFrom(ctx context.Context, id uuid.UUID, source string) error {
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE entities SET metadata_source = ?, metadata_fetched_at = ? WHERE id = ?`, source, domain.Timestamp(time.Now()), id.String())
	return err
}

func (q *Tx) Touch(ctx context.Context, id uuid.UUID) error {
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE entities SET updated_at = ? WHERE id = ?`, domain.Timestamp(time.Now()), id.String())
	return err
}

func (q *Queries) listed(f domain.ListFilter) (string, []any) {
	from, args := ofTypes(f.Types)
	visible := q.sees("e")
	switch {
	case f.ParentID != nil || f.RootOnly:
		only, types := amongTypes(f.Types)
		from, args = ` FROM entities e INDEXED BY idx_entities_parent WHERE e.deleted_at IS NULL AND e.parent_id IS ?`+only, append([]any{optID(f.ParentID)}, types...)
	case len(f.Types) == 0 || f.Newest:
		visible = q.seesInScan("e")
	}
	if f.Kind != "" {
		from, args = from+` AND json_extract(e.metadata, '$.kind') = ?`, append(args, f.Kind)
	}
	return from + ` AND ` + visible, args
}

func (q *Queries) FileIDs(ctx context.Context, f domain.ListFilter, sort domain.FileSort) ([]uuid.UUID, error) {
	f.Types, f.Newest = []domain.Type{domain.TypeFile}, true
	from, args := q.listed(f)
	order := `e.id DESC`
	switch sort {
	case domain.SortName:
		order = `e.title COLLATE NOCASE, e.id`
	case domain.SortLargest:
		order = `json_extract(e.metadata, '$.size') DESC, e.id DESC`
	}
	return scanIDs(q.db.QueryContext(ctx, `SELECT e.id`+from+` ORDER BY `+order, args...))
}

func (q *Queries) ListEntities(ctx context.Context, f domain.ListFilter) ([]domain.EntitySummary, error) {
	from, args := q.listed(f)
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	order := `e.updated_at DESC, e.id DESC`
	if f.Newest {
		order = `e.id DESC`
	}
	return q.scanSummaries(ctx, `SELECT `+summaryColumns+from+` ORDER BY `+order+` LIMIT ? OFFSET ?`,
		append(args, min(limit, 500), max(0, f.Offset))...)
}

func (q *Queries) scanSummaries(ctx context.Context, query string, args ...any) ([]domain.EntitySummary, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := []domain.EntitySummary{}
	for rows.Next() {
		e, err := scanSummary(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return q.withoutHiddenRefs(ctx, out)
}

func scanSummary(rows *sql.Rows, extra ...any) (domain.EntitySummary, error) {
	var e domain.EntitySummary
	var properties, metadata, created, updated string
	var parent sql.NullString
	dest := append([]any{&e.ID, &e.Type, &e.Title, &parent, &properties, &metadata, &e.Locked, &e.Version, &created, &updated}, extra...)
	if err := rows.Scan(dest...); err != nil {
		return e, err
	}
	e.ParentID, e.CreatedAt, e.UpdatedAt = parseOptID(parent), parseTime(created), parseTime(updated)
	e.Properties, e.Metadata = parseJSONMap(properties), parseJSONMap(metadata)
	return e, nil
}

func parseOptID(ns sql.NullString) *uuid.UUID {
	if id, err := uuid.Parse(ns.String); ns.Valid && err == nil {
		return &id
	}
	return nil
}

func (q *Queries) IsAncestor(ctx context.Context, ancestor, of uuid.UUID) (bool, error) {
	var hit bool
	err := q.db.QueryRowContext(ctx, `
		WITH RECURSIVE up(id) AS (
			SELECT parent_id FROM entities WHERE id = ? AND parent_id IS NOT NULL
			UNION
			SELECT e.parent_id FROM entities e JOIN up ON e.id = up.id WHERE e.parent_id IS NOT NULL
		)
		SELECT EXISTS (SELECT 1 FROM up WHERE id = ?)`, of.String(), ancestor.String()).Scan(&hit)
	return hit, err
}

func (q *Queries) EntityCounts(ctx context.Context) (map[domain.Type]int, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT e.type, COUNT(*) FROM entities e WHERE e.deleted_at IS NULL AND `+q.sees("e")+` GROUP BY e.type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[domain.Type]int{}
	for rows.Next() {
		var t domain.Type
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, rows.Err()
}

func (q *Queries) TitlesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT e.id, e.title FROM entities e WHERE e.id IN (SELECT value FROM json_each(?)) AND e.deleted_at IS NULL AND `+q.sees("e"), in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, err
		}
		out[id] = title
	}
	return out, rows.Err()
}
