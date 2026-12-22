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
			return domain.Invalid(f.Key, "there is no %s with this id", strings.Join(f.Targets, " or "))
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
	if md["key"] != from {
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
			`INSERT INTO file_texts (entity_id, text) VALUES (?, ?) ON CONFLICT(entity_id) DO UPDATE SET text = excluded.text`,
			id.String(), text)
		if err != nil {
			return err
		}
	}
	return q.syncSearch(ctx, id)
}

func (q *Queries) GetFileText(ctx context.Context, id uuid.UUID) (string, error) {
	var text string
	err := q.db.QueryRowContext(ctx, `SELECT text FROM file_texts WHERE entity_id = ? AND `+q.seesID("entity_id"), id.String()).Scan(&text)
	if isNoRows(err) {
		return "", nil
	}
	return text, err
}

type EpisodeKeys struct {
	Provider map[string]bool
	Numbered map[[2]int]bool
	Highest  int
}

const RemovedEpisodes = "removed_episodes"

func (q *Queries) EpisodeKeys(ctx context.Context, parentID uuid.UUID) (*EpisodeKeys, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT COALESCE(json_extract(e.metadata, '$.provider_id'), ''), COALESCE(json_extract(e.properties, '$.season'), 0),
			COALESCE(json_extract(e.properties, '$.number'), 0), e.deleted_at IS NOT NULL
		 FROM entities e WHERE e.parent_id = ?1 AND e.type = 'episode' AND `+q.seesID("e.parent_id")+`
		 UNION ALL
		 SELECT r.value, 0, 0, 1 FROM entities e, json_each(e.metadata, '$.`+RemovedEpisodes+`') r WHERE e.id = ?1 AND `+q.sees("e"), parentID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	keys := &EpisodeKeys{Provider: map[string]bool{}, Numbered: map[[2]int]bool{}}
	for rows.Next() {
		var key string
		var season, number float64
		var removed bool
		if err := rows.Scan(&key, &season, &number, &removed); err != nil {
			return nil, err
		}
		if key != "" {
			keys.Provider[key] = true
		}
		if !removed || key == "" {
			keys.Numbered[[2]int{int(season), int(number)}] = true
		}
		keys.Highest = max(keys.Highest, int(number))
	}
	return keys, rows.Err()
}

func (q *Queries) ListEntities(ctx context.Context, f domain.ListFilter) ([]domain.EntitySummary, error) {
	from, args := ofTypes(f.Types)
	visible := q.sees("e")
	switch {
	case f.ParentID != nil || f.RootOnly:
		only, types := amongTypes(f.Types)
		from, args = ` FROM entities e INDEXED BY idx_entities_parent WHERE e.deleted_at IS NULL AND e.parent_id IS ?`+only, append([]any{optID(f.ParentID)}, types...)
	case len(f.Types) == 0:
		visible = q.seesInScan("e")
	}
	if f.Kind != "" {
		from, args = from+` AND json_extract(e.metadata, '$.kind') = ?`, append(args, f.Kind)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 200
	}
	order := `e.updated_at DESC, e.id DESC`
	if f.Newest {
		order = `e.id DESC`
	}
	return q.scanSummaries(ctx, `SELECT `+summaryColumns+from+` AND `+visible+` ORDER BY `+order+` LIMIT ? OFFSET ?`,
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
	var properties, metadata, updated string
	var parent sql.NullString
	dest := append([]any{&e.ID, &e.Type, &e.Title, &parent, &properties, &metadata, &e.Locked, &e.Version, &updated}, extra...)
	if err := rows.Scan(dest...); err != nil {
		return e, err
	}
	e.ParentID, e.UpdatedAt = parseOptID(parent), parseTime(updated)
	e.Properties, e.Metadata = parseJSONMap(properties), parseJSONMap(metadata)
	e.Builtin, _ = e.Metadata["builtin"].(string)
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
		`INSERT INTO external_ids (entity_id, provider, external_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
		entityID.String(), provider, externalID)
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
		`INSERT OR REPLACE INTO article_copies (entity_id, html) VALUES (?, ?)`, entityID.String(), html)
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

func (q *Admin) UnreadFiles(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return scanIDs(q.db.QueryContext(ctx,
		`SELECT id FROM entities INDEXED BY idx_entities_file_unread WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.indexed') IS NULL
		 AND (json_extract(metadata, '$.index_after') IS NULL OR json_extract(metadata, '$.index_after') <= ?)
		 ORDER BY json_extract(metadata, '$.index_after') LIMIT ?`, domain.Timestamp(now), limit))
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

type SeriesMembership struct {
	SeriesID uuid.UUID
	Title    string
	Position float64
	Label    string
}

func (q *Queries) SeriesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]SeriesMembership, error) {
	out := map[uuid.UUID][]SeriesMembership{}
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT r.target_id, s.id, s.title, COALESCE(r.position, 0), r.label FROM relations r
		JOIN entities s ON s.id = r.source_id AND s.deleted_at IS NULL
		WHERE r.type = 'in_series' AND r.target_id IN (SELECT value FROM json_each(?)) AND `+q.sees("s")+` ORDER BY s.title`, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var m SeriesMembership
		if err := rows.Scan(&id, &m.SeriesID, &m.Title, &m.Position, &m.Label); err != nil {
			return nil, err
		}
		out[id] = append(out[id], m)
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
