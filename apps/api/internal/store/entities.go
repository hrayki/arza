package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Queries) InsertEntity(ctx context.Context, e *domain.Entity) error {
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
	var parentID, body, mdSrc, mdAt any
	if e.ParentID != nil {
		parentID = e.ParentID.String()
	}
	if e.Body != nil {
		body = *e.Body
	}
	if e.MetadataSource != nil {
		mdSrc = *e.MetadataSource
	}
	if e.MetadataFetchedAt != nil {
		mdAt = formatTime(*e.MetadataFetchedAt)
	}
	locked := 0
	if e.Locked {
		locked = 1
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO entities (id, type, title, body, properties, metadata, metadata_source, metadata_fetched_at, parent_id, version, locked, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID.String(), e.Type, e.Title, body, mustJSON(e.Properties), mustJSON(e.Metadata),
		mdSrc, mdAt, parentID, e.Version, locked, formatTime(e.CreatedAt), formatTime(e.UpdatedAt))
	if err != nil {
		return err
	}
	return q.SyncFTS(ctx, e.ID)
}

func (q *Queries) GetEntity(ctx context.Context, id uuid.UUID, includeDeleted bool) (*domain.Entity, error) {
	query := `SELECT id, type, title, body, properties, metadata, metadata_source, metadata_fetched_at, parent_id, version, locked, created_at, updated_at
	          FROM entities WHERE id = ?`
	if !includeDeleted {
		query += ` AND deleted_at IS NULL`
	}
	var idStr, typ, title, propsJSON, mdJSON, created, updated string
	var body, mdSrc, mdAt, parentStr sql.NullString
	var version, locked int
	err := q.db.QueryRowContext(ctx, query, id.String()).Scan(
		&idStr, &typ, &title, &body, &propsJSON, &mdJSON, &mdSrc, &mdAt, &parentStr, &version, &locked, &created, &updated)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	eid, _ := uuid.Parse(idStr)
	e := &domain.Entity{
		ID:                eid,
		Type:              typ,
		Title:             title,
		Properties:        parseJSONMap(propsJSON),
		Metadata:          parseJSONMap(mdJSON),
		MetadataFetchedAt: parseOptTime(mdAt),
		Version:           version,
		Locked:            locked != 0,
		CreatedAt:         parseTime(created),
		UpdatedAt:         parseTime(updated),
	}
	if body.Valid {
		s := body.String
		e.Body = &s
	}
	if mdSrc.Valid {
		s := mdSrc.String
		e.MetadataSource = &s
	}
	if parentStr.Valid && parentStr.String != "" {
		pid, _ := uuid.Parse(parentStr.String)
		e.ParentID = &pid
	}
	return e, nil
}

func (q *Queries) UpdateEntity(ctx context.Context, e *domain.Entity, expectedVersion *int) error {
	now := time.Now().UTC()
	var parentID, body any
	if e.ParentID != nil {
		parentID = e.ParentID.String()
	}
	if e.Body != nil {
		body = *e.Body
	}
	locked := 0
	if e.Locked {
		locked = 1
	}
	var res sql.Result
	var err error
	if expectedVersion != nil {
		res, err = q.db.ExecContext(ctx,
			`UPDATE entities SET title = ?, body = ?, properties = ?, parent_id = ?, locked = ?, version = version + 1, updated_at = ?
			 WHERE id = ? AND version = ? AND deleted_at IS NULL`,
			e.Title, body, mustJSON(e.Properties), parentID, locked, formatTime(now), e.ID.String(), *expectedVersion)
	} else {
		res, err = q.db.ExecContext(ctx,
			`UPDATE entities SET title = ?, body = ?, properties = ?, parent_id = ?, locked = ?, version = version + 1, updated_at = ?
			 WHERE id = ? AND deleted_at IS NULL`,
			e.Title, body, mustJSON(e.Properties), parentID, locked, formatTime(now), e.ID.String())
	}
	if err != nil {
		return err
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		if expectedVersion != nil {
			var cur int
			if q.db.QueryRowContext(ctx, `SELECT version FROM entities WHERE id = ? AND deleted_at IS NULL`, e.ID.String()).Scan(&cur) == nil {
				return &domain.ConflictError{Current: cur}
			}
		}
		return domain.ErrNotFound
	}
	e.Version++
	e.UpdatedAt = now
	return q.SyncFTS(ctx, e.ID)
}

func (q *Queries) SetMetadata(ctx context.Context, id uuid.UUID, md map[string]any, source string) error {
	now := formatTime(time.Now())
	_, err := q.db.ExecContext(ctx,
		`UPDATE entities SET metadata = ?, metadata_source = ?, metadata_fetched_at = ?, updated_at = ? WHERE id = ?`,
		mustJSON(md), source, now, now, id.String())
	return err
}

func (q *Queries) SoftDeleteEntity(ctx context.Context, id uuid.UUID) error {
	now := formatTime(time.Now())
	res, err := q.db.ExecContext(ctx,
		`UPDATE entities SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
		now, now, id.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	_, _ = q.db.ExecContext(ctx, `DELETE FROM entities_fts WHERE entity_id = ?`, id.String())
	_, _ = q.db.ExecContext(ctx, `DELETE FROM entities_trgm WHERE entity_id = ?`, id.String())
	return nil
}

func (q *Queries) RestoreEntity(ctx context.Context, id uuid.UUID) error {
	now := formatTime(time.Now())
	res, err := q.db.ExecContext(ctx,
		`UPDATE entities SET deleted_at = NULL, updated_at = ? WHERE id = ? AND deleted_at IS NOT NULL`,
		now, id.String())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return q.SyncFTS(ctx, id)
}

func (q *Queries) SyncFTS(ctx context.Context, id uuid.UUID) error {
	idStr := id.String()
	_, _ = q.db.ExecContext(ctx, `DELETE FROM entities_fts WHERE entity_id = ?`, idStr)
	_, _ = q.db.ExecContext(ctx, `DELETE FROM entities_trgm WHERE entity_id = ?`, idStr)

	var title string
	var body, docText sql.NullString
	var deleted sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT e.title, e.body, ft.text, e.deleted_at
		 FROM entities e LEFT JOIN file_texts ft ON ft.entity_id = e.id
		 WHERE e.id = ?`, idStr).Scan(&title, &body, &docText, &deleted)
	if err != nil || deleted.Valid {
		return nil
	}
	if _, err := q.db.ExecContext(ctx,
		`INSERT INTO entities_fts (entity_id, title, body, doc_text) VALUES (?, ?, ?, ?)`,
		idStr, title, body.String, docText.String); err != nil {
		return err
	}
	if title != "" {
		_, _ = q.db.ExecContext(ctx, `INSERT INTO entities_trgm (entity_id, title) VALUES (?, ?)`, idStr, title)
	}
	return nil
}

func (q *Queries) SetFileText(ctx context.Context, id uuid.UUID, text string) error {
	if text == "" {
		_, _ = q.db.ExecContext(ctx, `DELETE FROM file_texts WHERE entity_id = ?`, id.String())
	} else {
		_, err := q.db.ExecContext(ctx,
			`INSERT INTO file_texts (entity_id, text, indexed_at) VALUES (?, ?, ?)
			 ON CONFLICT(entity_id) DO UPDATE SET text = excluded.text, indexed_at = excluded.indexed_at`,
			id.String(), text, formatTime(time.Now()))
		if err != nil {
			return err
		}
	}
	return q.SyncFTS(ctx, id)
}

func (q *Queries) GetFileText(ctx context.Context, id uuid.UUID) (string, error) {
	var text string
	err := q.db.QueryRowContext(ctx, `SELECT text FROM file_texts WHERE entity_id = ?`, id.String()).Scan(&text)
	if isNoRows(err) {
		return "", nil
	}
	return text, err
}

type ListFilter struct {
	Types          []string
	ParentID       *uuid.UUID
	RootOnly       bool
	ExcludeLocked  bool
	IncludeDeleted bool
	Limit          int
	Offset         int
}

func (q *Queries) ChildEpisodeKeys(ctx context.Context, parentID uuid.UUID) (map[string]bool, int, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT COALESCE(json_extract(metadata, '$.provider_id'), ''), COALESCE(json_extract(properties, '$.number'), 0)
		 FROM entities WHERE parent_id = ? AND type = 'episode'`, parentID.String())
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	keys := map[string]bool{}
	highest := 0
	for rows.Next() {
		var key string
		var number float64
		if err := rows.Scan(&key, &number); err != nil {
			return nil, 0, err
		}
		if key != "" {
			keys[key] = true
		}
		highest = max(highest, int(number))
	}
	return keys, highest, rows.Err()
}

func (q *Queries) ListEntities(ctx context.Context, f ListFilter) ([]domain.EntitySummary, error) {
	var conds []string
	var args []any
	if !f.IncludeDeleted {
		conds = append(conds, "e.deleted_at IS NULL")
	}
	if len(f.Types) > 0 {
		ph := make([]string, len(f.Types))
		for i, t := range f.Types {
			ph[i] = "?"
			args = append(args, t)
		}
		conds = append(conds, "e.type IN ("+strings.Join(ph, ",")+")")
	}
	if f.ParentID != nil {
		conds = append(conds, "e.parent_id = ?")
		args = append(args, f.ParentID.String())
	} else if f.RootOnly {
		conds = append(conds, "e.parent_id IS NULL")
	}
	if f.ExcludeLocked {
		conds = append(conds, "e.id NOT IN (SELECT id FROM locked_tree)")
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	query := `SELECT e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at FROM entities e`
	if f.ExcludeLocked {
		query = lockedTreeCTE + query
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY e.updated_at DESC, e.id DESC LIMIT ? OFFSET ?"
	args = append(args, limit, max(0, f.Offset))
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return q.scanSummaries(ctx, rows, false, nil)
}

func (q *Queries) scanSummaries(ctx context.Context, rows *sql.Rows, excludeLocked bool, lockedFolders map[uuid.UUID]bool) ([]domain.EntitySummary, error) {
	out := []domain.EntitySummary{}
	for rows.Next() {
		var idStr, typ, title, propsJSON, mdJSON, updated string
		var parentStr sql.NullString
		var locked int
		if err := rows.Scan(&idStr, &typ, &title, &parentStr, &propsJSON, &mdJSON, &locked, &updated); err != nil {
			rows.Close()
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		var pid *uuid.UUID
		if parentStr.Valid && parentStr.String != "" {
			p, _ := uuid.Parse(parentStr.String)
			pid = &p
		}
		if excludeLocked && (locked != 0 || (pid != nil && lockedFolders[*pid])) {
			continue
		}
		md := parseJSONMap(mdJSON)
		builtin, _ := md["builtin"].(string)
		out = append(out, domain.EntitySummary{
			ID:         id,
			Type:       typ,
			Title:      title,
			ParentID:   pid,
			Properties: parseJSONMap(propsJSON),
			Metadata:   md,
			Locked:     locked != 0,
			Builtin:    builtin,
			UpdatedAt:  parseTime(updated),
		})
	}
	err := rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (q *Queries) lockedAncestors(ctx context.Context) map[uuid.UUID]bool {
	rows, err := q.db.QueryContext(ctx, `
		WITH RECURSIVE locked_tree(id) AS (
			SELECT id FROM entities WHERE locked = 1 AND deleted_at IS NULL
			UNION
			SELECT e.id FROM entities e JOIN locked_tree lt ON e.parent_id = lt.id WHERE e.deleted_at IS NULL
		)
		SELECT id FROM locked_tree`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			if id, err := uuid.Parse(s); err == nil {
				out[id] = true
			}
		}
	}
	return out
}

func (q *Queries) IsLockedOrInLockedFolder(ctx context.Context, id uuid.UUID) (bool, error) {
	var hit int
	err := q.db.QueryRowContext(ctx, `
		WITH RECURSIVE ancestors(id, parent_id, locked) AS (
			SELECT id, parent_id, locked FROM entities WHERE id = ?
			UNION
			SELECT e.id, e.parent_id, e.locked FROM entities e JOIN ancestors a ON e.id = a.parent_id
		)
		SELECT COUNT(*) FROM ancestors WHERE locked = 1`, id.String()).Scan(&hit)
	return hit > 0, err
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
		parts = append(parts, `"`+clean+`"*`)
	}
	return strings.Join(parts, " ")
}

func (q *Queries) SearchEntities(ctx context.Context, query string, types []string, excludeLocked bool, limit int) ([]domain.EntitySummary, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	ftsQuery := sanitizeFTS(query)
	if ftsQuery == "" {
		return []domain.EntitySummary{}, nil
	}
	typeCond := ""
	var typeArgs []any
	if len(types) > 0 {
		ph := make([]string, len(types))
		for i, t := range types {
			ph[i] = "?"
			typeArgs = append(typeArgs, t)
		}
		typeCond = " AND e.type IN (" + strings.Join(ph, ",") + ")"
	}
	lockCond := ""
	if excludeLocked {
		lockCond = " AND e.locked = 0"
	}

	var lockedSet map[uuid.UUID]bool
	if excludeLocked {
		lockedSet = q.lockedAncestors(ctx)
	}

	args := append([]any{ftsQuery}, typeArgs...)
	args = append(args, limit)
	rows, err := q.db.QueryContext(ctx,
		`SELECT e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at,
		        CASE WHEN e.type IN ('file', 'article') AND COALESCE(e.body, '') = ''
		             THEN snippet(entities_fts, 3, '[', ']', '...', 18)
		             ELSE snippet(entities_fts, 2, '[', ']', '...', 18) END
		 FROM entities_fts f
		 JOIN entities e ON e.id = f.entity_id
		 WHERE entities_fts MATCH ? AND e.deleted_at IS NULL`+typeCond+lockCond+`
		 ORDER BY bm25(entities_fts, 0.0, 10.0, 4.0, 1.0) LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}

	seen := map[uuid.UUID]bool{}
	out := []domain.EntitySummary{}
	for rows.Next() {
		var idStr, typ, title, propsJSON, mdJSON, updated, snip string
		var parentStr sql.NullString
		var locked int
		if err := rows.Scan(&idStr, &typ, &title, &parentStr, &propsJSON, &mdJSON, &locked, &updated, &snip); err != nil {
			rows.Close()
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		if excludeLocked && (locked != 0 || lockedSet[id]) {
			continue
		}
		var pid *uuid.UUID
		if parentStr.Valid && parentStr.String != "" {
			p, _ := uuid.Parse(parentStr.String)
			pid = &p
		}
		seen[id] = true
		out = append(out, domain.EntitySummary{
			ID: id, Type: typ, Title: title, ParentID: pid,
			Properties: parseJSONMap(propsJSON), Metadata: parseJSONMap(mdJSON),
			Locked: locked != 0, UpdatedAt: parseTime(updated), Snippet: snip,
		})
	}
	rows.Close()
	if len(out) < limit && len(strings.TrimSpace(query)) >= 3 {
		trgmQ := `"` + strings.ReplaceAll(strings.TrimSpace(query), `"`, "") + `"`
		tArgs := append([]any{trgmQ}, typeArgs...)
		tArgs = append(tArgs, limit)
		tRows, err := q.db.QueryContext(ctx,
			`SELECT e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at
			 FROM entities_trgm t
			 JOIN entities e ON e.id = t.entity_id
			 WHERE entities_trgm MATCH ? AND e.deleted_at IS NULL`+typeCond+lockCond+`
			 LIMIT ?`, tArgs...)
		if err == nil {
			for tRows.Next() && len(out) < limit {
				var idStr, typ, title, propsJSON, mdJSON, updated string
				var parentStr sql.NullString
				var locked int
				if err := tRows.Scan(&idStr, &typ, &title, &parentStr, &propsJSON, &mdJSON, &locked, &updated); err != nil {
					break
				}
				id, _ := uuid.Parse(idStr)
				if seen[id] || (excludeLocked && (locked != 0 || lockedSet[id])) {
					continue
				}
				var pid *uuid.UUID
				if parentStr.Valid && parentStr.String != "" {
					p, _ := uuid.Parse(parentStr.String)
					pid = &p
				}
				seen[id] = true
				out = append(out, domain.EntitySummary{
					ID: id, Type: typ, Title: title, ParentID: pid,
					Properties: parseJSONMap(propsJSON), Metadata: parseJSONMap(mdJSON),
					Locked: locked != 0, UpdatedAt: parseTime(updated),
				})
			}
			tRows.Close()
		}
	}
	return out, nil
}

func (q *Queries) FileByHash(ctx context.Context, hash string) (uuid.UUID, bool, error) {
	var idStr string
	err := q.db.QueryRowContext(ctx,
		`SELECT id FROM entities WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.sha256') = ? LIMIT 1`,
		hash).Scan(&idStr)
	if isNoRows(err) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	id, _ := uuid.Parse(idStr)
	return id, true, nil
}

func (q *Queries) BuiltinFolder(ctx context.Context, name string) (*domain.Entity, error) {
	var idStr string
	err := q.db.QueryRowContext(ctx,
		`SELECT id FROM entities WHERE type = 'file_folder' AND deleted_at IS NULL AND json_extract(metadata, '$.builtin') = ? LIMIT 1`,
		name).Scan(&idStr)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	id, _ := uuid.Parse(idStr)
	return q.GetEntity(ctx, id, false)
}

func (q *Queries) UpsertRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType, label string, pos *float64) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO relations (id, source_id, target_id, type, position, label, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(source_id, target_id, type) DO UPDATE SET position = excluded.position, label = excluded.label`,
		domain.NewID().String(), sourceID.String(), targetID.String(), relType, pos, label, formatTime(time.Now()))
	return err
}

func (q *Queries) DeleteRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType string) error {
	_, err := q.db.ExecContext(ctx,
		`DELETE FROM relations WHERE source_id = ? AND target_id = ? AND type = ?`,
		sourceID.String(), targetID.String(), relType)
	return err
}

func (q *Queries) GetRelation(ctx context.Context, sourceID, targetID uuid.UUID, relType string) (*domain.Relation, error) {
	var label string
	var pos sql.NullFloat64
	err := q.db.QueryRowContext(ctx,
		`SELECT label, position FROM relations WHERE source_id = ? AND target_id = ? AND type = ?`,
		sourceID.String(), targetID.String(), relType).Scan(&label, &pos)
	if isNoRows(err) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r := &domain.Relation{SourceID: sourceID, TargetID: targetID, Type: relType, Label: label}
	if pos.Valid {
		r.Position = &pos.Float64
	}
	return r, nil
}

func (q *Queries) RelationTargets(ctx context.Context, sourceID uuid.UUID, relType string) ([]uuid.UUID, error) {
	return scanIDs(q.db.QueryContext(ctx,
		`SELECT target_id FROM relations WHERE source_id = ? AND type = ? ORDER BY COALESCE(position, 0), created_at`,
		sourceID.String(), relType))
}

type LabeledTarget struct {
	TargetID uuid.UUID
	Position float64
	Label    string
}

func (q *Queries) ReplaceLabeledRelations(ctx context.Context, sourceID uuid.UUID, relType string, entries []LabeledTarget) error {
	if _, err := q.db.ExecContext(ctx, `DELETE FROM relations WHERE source_id = ? AND type = ?`, sourceID.String(), relType); err != nil {
		return err
	}
	for _, entry := range entries {
		pos := entry.Position
		if err := q.UpsertRelation(ctx, sourceID, entry.TargetID, relType, entry.Label, &pos); err != nil {
			return err
		}
	}
	return nil
}

func (q *Queries) ListRelationsByType(ctx context.Context, relType string) ([]domain.Relation, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT r.id, r.source_id, r.target_id, r.type, r.position, r.label, r.created_at
		 FROM relations r
		 JOIN entities s ON s.id = r.source_id AND s.deleted_at IS NULL
		 JOIN entities t ON t.id = r.target_id AND t.deleted_at IS NULL
		 WHERE r.type = ?
		 ORDER BY COALESCE(r.position, 0), r.created_at`,
		relType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Relation{}
	for rows.Next() {
		var idStr, srcStr, dstStr, typ, label, created string
		var pos sql.NullFloat64
		if err := rows.Scan(&idStr, &srcStr, &dstStr, &typ, &pos, &label, &created); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		src, _ := uuid.Parse(srcStr)
		dst, _ := uuid.Parse(dstStr)
		var p *float64
		if pos.Valid {
			v := pos.Float64
			p = &v
		}
		out = append(out, domain.Relation{
			ID: id, SourceID: src, TargetID: dst, Type: typ,
			Position: p, Label: label, CreatedAt: parseTime(created),
		})
	}
	return out, rows.Err()
}

func (q *Queries) ReplaceRelations(ctx context.Context, sourceID uuid.UUID, relType string, targets []uuid.UUID) error {
	if _, err := q.db.ExecContext(ctx, `DELETE FROM relations WHERE source_id = ? AND type = ?`, sourceID.String(), relType); err != nil {
		return err
	}
	for i, t := range targets {
		p := float64(i)
		if err := q.UpsertRelation(ctx, sourceID, t, relType, "", &p); err != nil {
			return err
		}
	}
	return nil
}

func (q *Queries) ListRelations(ctx context.Context, entityID uuid.UUID) ([]domain.Relation, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id, source_id, target_id, type, position, label, created_at
		 FROM relations WHERE source_id = ? OR target_id = ? ORDER BY COALESCE(position, 0), created_at`,
		entityID.String(), entityID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Relation{}
	for rows.Next() {
		var idStr, srcStr, dstStr, typ, label, created string
		var pos sql.NullFloat64
		if err := rows.Scan(&idStr, &srcStr, &dstStr, &typ, &pos, &label, &created); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		src, _ := uuid.Parse(srcStr)
		dst, _ := uuid.Parse(dstStr)
		var p *float64
		if pos.Valid {
			v := pos.Float64
			p = &v
		}
		out = append(out, domain.Relation{
			ID: id, SourceID: src, TargetID: dst, Type: typ,
			Position: p, Label: label, CreatedAt: parseTime(created),
		})
	}
	return out, rows.Err()
}

func (q *Queries) SetExternalID(ctx context.Context, entityID uuid.UUID, provider, externalID string) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO external_ids (entity_id, provider, external_id, created_at) VALUES (?, ?, ?, ?)`,
		entityID.String(), provider, externalID, formatTime(time.Now()))
	return err
}

func (q *Queries) FindByExternalID(ctx context.Context, provider, externalID string) (uuid.UUID, bool, error) {
	var idStr string
	err := q.db.QueryRowContext(ctx,
		`SELECT e.id FROM external_ids x JOIN entities e ON e.id = x.entity_id
		 WHERE x.provider = ? AND x.external_id = ? AND e.deleted_at IS NULL`,
		provider, externalID).Scan(&idStr)
	if isNoRows(err) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	id, _ := uuid.Parse(idStr)
	return id, true, nil
}

func (q *Queries) PutArticleCopy(ctx context.Context, entityID uuid.UUID, html string) error {
	_, err := q.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO article_copies (entity_id, html, fetched_at) VALUES (?, ?, ?)`,
		entityID.String(), html, formatTime(time.Now()))
	return err
}

func (q *Queries) GetArticleCopy(ctx context.Context, entityID uuid.UUID) (string, error) {
	var html string
	err := q.db.QueryRowContext(ctx, `SELECT html FROM article_copies WHERE entity_id = ?`, entityID.String()).Scan(&html)
	if isNoRows(err) {
		return "", domain.ErrNotFound
	}
	return html, err
}

func (q *Queries) PendingFileIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id FROM entities WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.indexed') IS NULL LIMIT ?`,
		limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var s string
		if rows.Scan(&s) == nil {
			if id, err := uuid.Parse(s); err == nil {
				out = append(out, id)
			}
		}
	}
	return out, rows.Err()
}

func (q *Queries) EntityCounts(ctx context.Context) (map[string]int, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT type, COUNT(*) FROM entities WHERE deleted_at IS NULL GROUP BY type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, rows.Err()
}

func (q *Queries) AllEntitiesForExport(ctx context.Context) ([]domain.Entity, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT id FROM entities WHERE deleted_at IS NULL ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return nil, err
		}
		if id, err := uuid.Parse(s); err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	out := make([]domain.Entity, 0, len(ids))
	for _, id := range ids {
		e, err := q.GetEntity(ctx, id, false)
		if err != nil {
			return nil, fmt.Errorf("export entity %s: %w", id, err)
		}
		out = append(out, *e)
	}
	return out, nil
}
