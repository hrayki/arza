package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/db"
	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Tx) InsertEntity(ctx context.Context, e *domain.Entity) error {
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
	if err := q.mayStore(ctx, e); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO entities (id, type, title, body, properties, metadata, metadata_source, metadata_fetched_at, parent_id, version, locked, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID.String(), e.Type, e.Title, body, mustJSON(e.StoredProperties()), mustJSON(e.Metadata),
		mdSrc, mdAt, parentID, e.Version, e.Locked, formatTime(e.CreatedAt), formatTime(e.UpdatedAt))
	if err != nil {
		return err
	}
	return q.SyncFTS(ctx, e.ID)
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
			return domain.Invalid(f.Key, "there is no %s with this id", strings.Join(f.Targets, " or "))
		}
	}
	return nil
}

func (q *Queries) GetEntity(ctx context.Context, id uuid.UUID, includeDeleted bool) (*domain.Entity, error) {
	query := `SELECT e.id, e.type, e.title, e.body, e.properties, e.metadata, e.metadata_source, e.metadata_fetched_at, e.parent_id, e.version, e.locked, e.created_at, e.updated_at
	          FROM entities e WHERE e.id = ? AND ` + q.sees("e")
	if !includeDeleted {
		query += ` AND e.deleted_at IS NULL`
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
	e.ParentID = parseOptID(parentStr)
	hidden, err := q.hiddenRefs(ctx, 1, func(int) (string, map[string]any) { return e.Type, e.Properties })
	if err != nil {
		return nil, err
	}
	for _, key := range hidden(0) {
		e.Withhold(key)
	}
	return e, nil
}

func (q *Tx) UpdateEntity(ctx context.Context, e *domain.Entity, expectedVersion *int) error {
	now := time.Now().UTC()
	var parentID, body any
	if e.ParentID != nil {
		parentID = e.ParentID.String()
	}
	if e.Body != nil {
		body = *e.Body
	}
	if err := q.mayStore(ctx, e); err != nil {
		return err
	}
	if err := q.reach(ctx, e.ID); err != nil {
		return err
	}
	var res sql.Result
	var err error
	if expectedVersion != nil {
		res, err = q.db.ExecContext(ctx,
			`UPDATE entities SET title = ?, body = ?, properties = ?, parent_id = ?, locked = ?, version = version + 1, updated_at = ?
			 WHERE id = ? AND version = ? AND deleted_at IS NULL`,
			e.Title, body, mustJSON(e.StoredProperties()), parentID, e.Locked, formatTime(now), e.ID.String(), *expectedVersion)
	} else {
		res, err = q.db.ExecContext(ctx,
			`UPDATE entities SET title = ?, body = ?, properties = ?, parent_id = ?, locked = ?, version = version + 1, updated_at = ?
			 WHERE id = ? AND deleted_at IS NULL`,
			e.Title, body, mustJSON(e.StoredProperties()), parentID, e.Locked, formatTime(now), e.ID.String())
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

func (q *Tx) SetMetadata(ctx context.Context, id uuid.UUID, md map[string]any, source string) error {
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	now := formatTime(time.Now())
	_, err := q.db.ExecContext(ctx,
		`UPDATE entities SET metadata = ?, metadata_source = ?, metadata_fetched_at = ?, updated_at = ? WHERE id = ?`,
		mustJSON(md), source, now, now, id.String())
	if err != nil {
		return err
	}
	return q.SyncFTS(ctx, id)
}

func (q *Tx) SyncFTS(ctx context.Context, id uuid.UUID) error {
	typ, err := q.syncFTS(ctx, id)
	if err != nil {
		return err
	}
	return q.syncNamedBy(ctx, id, typ)
}

func (q *Tx) syncFTS(ctx context.Context, id uuid.UUID) (string, error) {
	idStr := id.String()
	_, _ = q.db.ExecContext(ctx, `DELETE FROM entities_fts WHERE entity_id = ?`, idStr)
	_, _ = q.db.ExecContext(ctx, `DELETE FROM entities_trgm WHERE entity_id = ?`, idStr)

	var typ, title, people string
	var body, docText sql.NullString
	var deleted sql.NullString
	err := q.db.QueryRowContext(ctx,
		`SELECT e.type, e.title, `+db.FTSPeople+`, e.body, ft.text, e.deleted_at
		 FROM entities e LEFT JOIN file_texts ft ON ft.entity_id = e.id
		 WHERE e.id = ?`, idStr).Scan(&typ, &title, &people, &body, &docText, &deleted)
	if isNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if deleted.Valid {
		return typ, nil
	}
	if _, err := q.db.ExecContext(ctx,
		`INSERT INTO entities_fts (entity_id, title, people, body, doc_text) VALUES (?, ?, ?, ?, ?)`,
		idStr, title, people, body.String, docText.String); err != nil {
		return typ, err
	}
	if title != "" || people != "" {
		_, _ = q.db.ExecContext(ctx, `INSERT INTO entities_trgm (entity_id, title, people) VALUES (?, ?, ?)`, idStr, title, people)
	}
	return typ, nil
}

func (q *Tx) syncNamedBy(ctx context.Context, id uuid.UUID, typ string) error {
	var ids []uuid.UUID
	var err error
	switch typ {
	case "series":
		ids, err = scanIDs(q.db.QueryContext(ctx,
			`SELECT target_id FROM relations WHERE source_id = ? AND type = ?`, id.String(), domain.RelationInSeries))
	case "artist", "album":
		ids, err = scanIDs(q.db.QueryContext(ctx,
			`SELECT id FROM entities WHERE type IN ('track', 'album') AND deleted_at IS NULL
			 AND (json_extract(properties, '$.artist') = ? OR json_extract(properties, '$.album') = ?)`, id.String(), id.String()))
	default:
		return nil
	}
	if err != nil {
		return err
	}
	for _, other := range ids {
		if _, err := q.syncFTS(ctx, other); err != nil {
			return err
		}
	}
	return nil
}

func (q *Tx) SetFileText(ctx context.Context, id uuid.UUID, text string) error {
	if err := q.reach(ctx, id); err != nil {
		return err
	}
	if text == "" {
		if _, err := q.db.ExecContext(ctx, `DELETE FROM file_texts WHERE entity_id = ?`, id.String()); err != nil {
			return err
		}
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
	err := q.db.QueryRowContext(ctx, `SELECT text FROM file_texts WHERE entity_id = ? AND `+q.seesID("entity_id"), id.String()).Scan(&text)
	if isNoRows(err) {
		return "", nil
	}
	return text, err
}

type ListFilter struct {
	Types    []string
	ParentID *uuid.UUID
	RootOnly bool
	Limit    int
	Offset   int
}

type EpisodeKeys struct {
	Provider map[string]bool
	Live     map[string]bool
	Numbered map[[2]int]bool
	Highest  int
}

func (q *Queries) EpisodeKeys(ctx context.Context, parentID uuid.UUID) (*EpisodeKeys, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT COALESCE(json_extract(e.metadata, '$.provider_id'), ''), COALESCE(json_extract(e.properties, '$.season'), 0),
			COALESCE(json_extract(e.properties, '$.number'), 0), e.deleted_at IS NULL
		 FROM entities e WHERE e.parent_id = ? AND e.type = 'episode' AND `+q.seesID("e.parent_id"), parentID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := &EpisodeKeys{Provider: map[string]bool{}, Live: map[string]bool{}, Numbered: map[[2]int]bool{}}
	for rows.Next() {
		var key string
		var season, number float64
		var live bool
		if err := rows.Scan(&key, &season, &number, &live); err != nil {
			return nil, err
		}
		if key != "" {
			keys.Provider[key] = true
		}
		if live {
			keys.Live[key] = key != ""
			keys.Numbered[[2]int{int(season), int(number)}] = true
		}
		keys.Highest = max(keys.Highest, int(number))
	}
	return keys, rows.Err()
}

func (q *Queries) ListEntities(ctx context.Context, f ListFilter) ([]domain.EntitySummary, error) {
	query := `SELECT ` + summaryColumns + ` FROM entities e WHERE e.deleted_at IS NULL`
	cond, args := ofTypes(f.Types)
	query += cond
	visible := q.sees("e")
	if len(f.Types) == 0 && f.ParentID == nil {
		visible = q.seesInScan("e")
	}
	if f.ParentID != nil {
		query += ` AND e.parent_id = ?`
		args = append(args, f.ParentID.String())
	} else if f.RootOnly {
		query += ` AND e.parent_id IS NULL`
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	args = append(args, min(limit, 500), max(0, f.Offset))
	return q.scanSummaries(ctx, query+` AND `+visible+` ORDER BY e.updated_at DESC, e.id DESC LIMIT ? OFFSET ?`, args...)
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
	var idStr, typ, title, propsJSON, mdJSON, updated string
	var parentStr sql.NullString
	var locked int
	dest := append([]any{&idStr, &typ, &title, &parentStr, &propsJSON, &mdJSON, &locked, &updated}, extra...)
	if err := rows.Scan(dest...); err != nil {
		return domain.EntitySummary{}, err
	}
	id, err := uuid.Parse(idStr)
	if err != nil {
		return domain.EntitySummary{}, err
	}
	md := parseJSONMap(mdJSON)
	builtin, _ := md["builtin"].(string)
	return domain.EntitySummary{
		ID: id, Type: typ, Title: title, ParentID: parseOptID(parentStr),
		Properties: parseJSONMap(propsJSON), Metadata: md,
		Locked: locked != 0, Builtin: builtin, UpdatedAt: parseTime(updated),
	}, nil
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

func (q *Queries) FileByHash(ctx context.Context, hash string) (uuid.UUID, bool, error) {
	return q.fileByHash(ctx, hash, ``)
}

func (q *Queries) FileByHashIn(ctx context.Context, hash string, folderID *uuid.UUID) (uuid.UUID, bool, error) {
	if folderID == nil {
		return q.fileByHash(ctx, hash, ` AND e.parent_id IS NULL`)
	}
	return q.fileByHash(ctx, hash, ` AND e.parent_id = ?`, folderID.String())
}

func (q *Queries) fileByHash(ctx context.Context, hash, cond string, args ...any) (uuid.UUID, bool, error) {
	found, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT e.id FROM entities e WHERE e.type = 'file' AND e.deleted_at IS NULL AND json_extract(e.metadata, '$.sha256') = ?`+cond+
			` AND `+q.sees("e")+` LIMIT 1`, append([]any{hash}, args...)...))
	if err != nil || len(found) == 0 {
		return uuid.Nil, false, err
	}
	return found[0], true, nil
}

func (q *Queries) BuiltinFolder(ctx context.Context, name string) (*domain.Entity, error) {
	found, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM entities WHERE type = 'file_folder' AND deleted_at IS NULL AND json_extract(metadata, '$.builtin') = ? LIMIT 1`, name))
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return q.GetEntity(ctx, found[0], false)
}

func (q *Tx) SetExternalID(ctx context.Context, entityID uuid.UUID, provider, externalID string) error {
	if err := q.reach(ctx, entityID); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO external_ids (entity_id, provider, external_id, created_at) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
		entityID.String(), provider, externalID, formatTime(time.Now()))
	return err
}

type KnownTitle struct {
	ID      uuid.UUID
	Trashed bool
}

func (q *Queries) FindByExternalID(ctx context.Context, provider, externalID string) (*KnownTitle, error) {
	known, typ, seen := KnownTitle{}, "", false
	err := q.db.QueryRowContext(ctx,
		`SELECT e.id, e.deleted_at IS NOT NULL, e.type, `+q.sees("e")+` FROM external_ids x JOIN entities e ON e.id = x.entity_id
		 WHERE x.provider = ? AND x.external_id = ?`, provider, externalID).Scan(&known.ID, &known.Trashed, &typ, &seen)
	if err == nil && !seen {
		err = q.db.QueryRowContext(ctx,
			`SELECT e.id, e.deleted_at IS NOT NULL FROM entities e WHERE e.type = ? AND json_extract(e.metadata, '$.provider') = ?
			 AND json_extract(e.metadata, '$.provider_id') = ? AND `+q.sees("e")+` ORDER BY e.deleted_at IS NOT NULL, e.created_at LIMIT 1`,
			typ, provider, externalID).Scan(&known.ID, &known.Trashed)
	}
	if isNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &known, nil
}

func (q *Tx) PutArticleCopy(ctx context.Context, entityID uuid.UUID, html string) error {
	if err := q.reach(ctx, entityID); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO article_copies (entity_id, html, fetched_at) VALUES (?, ?, ?)`,
		entityID.String(), html, formatTime(time.Now()))
	return err
}

func (q *Queries) GetArticleCopy(ctx context.Context, entityID uuid.UUID) (string, error) {
	var html string
	err := q.db.QueryRowContext(ctx, `SELECT html FROM article_copies WHERE entity_id = ? AND `+q.seesID("entity_id"), entityID.String()).Scan(&html)
	if isNoRows(err) {
		return "", domain.ErrNotFound
	}
	return html, err
}

func (q *Admin) PendingFileIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	return scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM entities WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.indexed') IS NULL LIMIT ?`, limit))
}

func (q *Queries) EntityCounts(ctx context.Context) (map[string]int, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT e.type, COUNT(*) FROM entities e WHERE e.deleted_at IS NULL AND `+q.sees("e")+` GROUP BY e.type`)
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
	ids, err := scanIDs(q.db.QueryContext(ctx,
		`SELECT e.id FROM entities e WHERE e.deleted_at IS NULL AND `+q.sees("e")+` ORDER BY e.created_at ASC, e.id ASC`))
	if err != nil {
		return nil, err
	}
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

type SeriesMembership struct {
	SeriesID uuid.UUID
	Title    string
	Position float64
	Label    string
}

func idArgs(ids []uuid.UUID) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id.String()
	}
	return "?" + strings.Repeat(",?", len(ids)-1), args
}

func (q *Queries) SeriesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]SeriesMembership, error) {
	out := map[uuid.UUID][]SeriesMembership{}
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := idArgs(ids)
	query := `SELECT r.target_id, s.id, s.title, COALESCE(r.position, 0), r.label FROM relations r
		JOIN entities s ON s.id = r.source_id AND s.deleted_at IS NULL
		WHERE r.type = 'in_series' AND r.target_id IN (` + ph + `) AND ` + q.sees("s")
	rows, err := q.db.QueryContext(ctx, query+` ORDER BY s.title`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var target, sid string
		var m SeriesMembership
		if err := rows.Scan(&target, &sid, &m.Title, &m.Position, &m.Label); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(target)
		m.SeriesID, _ = uuid.Parse(sid)
		out[id] = append(out[id], m)
	}
	return out, rows.Err()
}

func (q *Queries) TitlesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	ph, args := idArgs(ids)
	rows, err := q.db.QueryContext(ctx, `SELECT e.id, e.title FROM entities e WHERE e.deleted_at IS NULL AND e.id IN (`+ph+`) AND `+q.sees("e"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var idStr, title string
		if err := rows.Scan(&idStr, &title); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		out[id] = title
	}
	return out, rows.Err()
}
