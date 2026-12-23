package db

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const (
	CurrentSchemaVersion = 9
	oldestSchemaVersion  = 6
)

const FTSPeople = `COALESCE((SELECT group_concat(v, ' ') FROM (SELECT DISTINCT trim(p.value) AS v FROM (
	SELECT value FROM json_each(e.metadata, '$.authors')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.directors')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.cast')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.developers')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.publishers')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.publisher')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.network')
	UNION ALL SELECT value FROM json_each(e.metadata, '$.series')
	UNION ALL SELECT a.title FROM entities a
		WHERE a.id IN (json_extract(e.properties, '$.artist'), json_extract(e.properties, '$.album')) AND a.deleted_at IS NULL AND a.locked = 0
	UNION ALL SELECT s.title FROM relations r JOIN entities s ON s.id = r.source_id
		WHERE r.target_id = e.id AND r.type = 'in_series' AND s.deleted_at IS NULL AND s.locked = 0
) p WHERE typeof(p.value) = 'text' AND trim(p.value) != '')), '')`

var migrations = map[int]func(*sql.Tx) error{9: fromRelease050}

func fromRelease050(tx *sql.Tx) error {
	for _, part := range []func(*sql.Tx) error{
		run(dropRemovedFeatures), run(dropUnused), fixedWidthTimes, photosInOwnersZone, run(readFilesAgain), run(addNew), run(FillOccasions), finishedDays, titlesWithoutSites, splitAlbums, run(rebuildSearch),
	} {
		if err := part(tx); err != nil {
			return err
		}
	}
	return nil
}

func run(script string) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		_, err := tx.Exec(script)
		return err
	}
}

const dropRemovedFeatures = `
DROP TABLE IF EXISTS devices;
CREATE TEMP TABLE removed AS SELECT id FROM entities
	WHERE type IN ('money_account', 'transaction', 'budget', 'workout', 'routine', 'measurement', 'health_day');
DELETE FROM activity WHERE json_extract(changes_json, '$.target') IN (SELECT id FROM removed)
	OR json_extract(changes_json, '$.type') IN ('computer', 'money_account', 'transaction', 'budget', 'workout', 'routine', 'measurement', 'health_day')
	OR json_extract(changes_json, '$.setting') IN ('allow_computers', 'currency', 'weight_unit');
DELETE FROM notifications WHERE entity_id IN (SELECT id FROM removed);
DELETE FROM entities WHERE id IN (SELECT id FROM removed);
DROP TABLE removed;
DELETE FROM settings WHERE key IN ('allow_computers', 'currency', 'weight_unit');
UPDATE entities SET properties = json_remove(properties, '$.cost', '$.currency', '$.subscription') WHERE type = 'event';
`

const dropUnused = `
DROP INDEX IF EXISTS idx_notifications_unsent;
ALTER TABLE notifications DROP COLUMN pushed_at;
ALTER TABLE settings DROP COLUMN updated_at;
ALTER TABLE file_texts DROP COLUMN indexed_at;
ALTER TABLE article_copies DROP COLUMN fetched_at;
ALTER TABLE external_ids DROP COLUMN created_at;
DROP INDEX IF EXISTS idx_entities_file_dhash;
`

var timeColumns = map[string][]string{
	"account":          {"totp_enabled_at", "created_at", "updated_at"},
	"account_links":    {"expires_at", "used_at", "created_at"},
	"sessions":         {"created_at", "expires_at", "last_seen_at", "revoked_at"},
	"login_challenges": {"expires_at"},
	"oauth_clients":    {"created_at"},
	"oauth_grants":     {"code_expires", "created_at", "last_used_at", "revoked_at"},
	"api_tokens":       {"created_at", "last_used_at", "expires_at", "revoked_at"},
	"entities":         {"metadata_fetched_at", "created_at", "updated_at", "deleted_at"},
	"relations":        {"created_at"},
	"activity":         {"undone_at", "created_at"},
	"uploads":          {"created_at", "expires_at"},
	"notifications":    {"created_at", "read_at"},
	"push_devices":     {"created_at", "last_seen_at"},
	"music_listens":    {"played_at"},
	"file_links":       {"created_at", "expires_at", "used_at"},
}

func fixedWidthTimes(tx *sql.Tx) error {
	for table, columns := range timeColumns {
		set := make([]string, len(columns))
		for i, c := range columns {
			set[i] = c + ` = CASE WHEN ` + c + ` GLOB '????-??-??T??:??:??*Z' THEN substr(` + c + `, 1, 19) || '.' ||
				substr(rtrim(substr(` + c + `, 21), 'Z') || '000000000', 1, 9) || 'Z' ELSE ` + c + ` END`
		}
		if _, err := tx.Exec(`UPDATE ` + table + ` SET ` + strings.Join(set, ", ")); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return nil
}

func ownersZone(tx *sql.Tx) (*time.Location, error) {
	var name string
	err := tx.QueryRow(`SELECT json_extract(value_json, '$') FROM settings WHERE key = 'time_zone'`).Scan(&name)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if zone, err := time.LoadLocation(name); err == nil && name != "" {
		return zone, nil
	}
	return time.UTC, nil
}

func finishedDays(tx *sql.Tx) error {
	owners, err := ownersZone(tx)
	if err != nil {
		return err
	}
	finished, err := timesBy(tx, `SELECT e.id, MAX(a.created_at) FROM entities e JOIN activity a ON a.entity_id = e.id
		WHERE e.type IN ('movie', 'show', 'book', 'game', 'podcast', 'article') AND json_extract(e.properties, '$.status') = 'done'
			AND a.action = 'updated' AND json_type(a.changes_json, '$.before.properties') = 'object'
			AND COALESCE(json_extract(a.changes_json, '$.before.properties.status'), '') != 'done'
		GROUP BY e.id`)
	if err != nil {
		return err
	}
	for id, at := range finished {
		if _, err := tx.Exec(`UPDATE entities SET properties = json_set(properties, '$.finished_on', ?) WHERE id = ?`, at.In(owners).Format(time.DateOnly), id); err != nil {
			return err
		}
	}
	return nil
}

func titlesWithoutSites(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id, title, json_extract(metadata, '$.site') FROM entities WHERE type = 'article' AND json_extract(metadata, '$.site') != ''`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type article struct{ id, title, site string }
	var changed []article
	for rows.Next() {
		var a article
		if err := rows.Scan(&a.id, &a.title, &a.site); err != nil {
			return err
		}
		if title, site := domain.TitleWithoutSite(a.title, a.site); title != a.title {
			changed = append(changed, article{a.id, title, site})
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, a := range changed {
		if _, err := tx.Exec(`UPDATE entities SET title = ?, metadata = json_set(metadata, '$.site', ?) WHERE id = ?`, a.title, a.site, a.id); err != nil {
			return err
		}
	}
	return nil
}

func photosInOwnersZone(tx *sql.Tx) error {
	owners, err := ownersZone(tx)
	if err != nil {
		return err
	}
	taken, err := timesBy(tx, `SELECT id, json_extract(metadata, '$.taken_at') FROM entities WHERE type = 'file' AND json_type(metadata, '$.taken_at') = 'text'`)
	if err != nil {
		return err
	}
	for id, at := range taken {
		at = domain.SameClock(at.In(time.Local), owners)
		if _, err := tx.Exec(`UPDATE entities SET metadata = json_set(metadata, '$.taken_at', ?) WHERE id = ?`, domain.Timestamp(at), id); err != nil {
			return err
		}
	}
	return nil
}

func timesBy(tx *sql.Tx, query string) (map[string]time.Time, error) {
	rows, err := tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	times := map[string]time.Time{}
	for rows.Next() {
		var id, at string
		if err := rows.Scan(&id, &at); err != nil {
			return nil, err
		}
		if t, err := time.Parse(time.RFC3339Nano, at); err == nil {
			times[id] = t
		}
	}
	return times, rows.Err()
}

const addNew = `
ALTER TABLE uploads ADD COLUMN file_id TEXT;
CREATE TABLE stray_blobs (
    key      TEXT PRIMARY KEY,
    found_at TEXT NOT NULL
);
CREATE INDEX idx_entities_recent ON entities(updated_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_entities_photos ON entities(COALESCE(NULLIF(json_extract(metadata, '$.taken_at'), ''), created_at), id, parent_id)
	WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.kind') IN ('image', 'video');
CREATE INDEX idx_entities_favourites ON entities(COALESCE(NULLIF(json_extract(metadata, '$.taken_at'), ''), created_at), id, parent_id)
	WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.kind') IN ('image', 'video') AND json_extract(properties, '$.favourite') = 1;
CREATE INDEX idx_entities_file_unread ON entities(json_extract(metadata, '$.index_after'))
	WHERE type = 'file' AND deleted_at IS NULL AND json_extract(metadata, '$.indexed') IS NULL;
CREATE INDEX idx_entities_reminding ON entities(id)
	WHERE type = 'event' AND deleted_at IS NULL AND json_extract(properties, '$.remind_minutes_before') IS NOT NULL;
CREATE INDEX idx_entities_files_added ON entities(id)
	WHERE type = 'file' AND deleted_at IS NULL AND COALESCE(json_extract(metadata, '$.kind'), '') NOT IN ('image', 'video', 'audio');
CREATE INDEX idx_entities_episodes ON entities(parent_id, COALESCE(json_extract(properties, '$.season'), 0), COALESCE(json_extract(properties, '$.number'), 0), created_at,
	id, COALESCE(json_extract(properties, '$.done'), 0), COALESCE(json_extract(metadata, '$.aired'), '')) WHERE type = 'episode' AND deleted_at IS NULL;
ALTER TABLE notifications ADD COLUMN occasion TEXT;
CREATE UNIQUE INDEX idx_notifications_occasion ON notifications(entity_id, occasion) WHERE occasion IS NOT NULL;
`

const FillOccasions = `
UPDATE OR IGNORE notifications SET occasion = substr(body, 5)
WHERE occasion IS NULL AND kind = 'reminder' AND body GLOB 'Due ????-??-?? ??:??';
`

const readFilesAgain = `
UPDATE entities SET metadata = json_remove(metadata, '$.indexed') WHERE type = 'file' AND (
	(json_extract(metadata, '$.kind') IN ('image', 'video', 'pdf') AND json_extract(metadata, '$.thumb') IS NULL)
	OR (json_extract(metadata, '$.kind') = 'image' AND json_extract(metadata, '$.dhash') IS NULL));
`

const rebuildSearch = `
DROP TABLE entities_fts;
DROP TABLE entities_trgm;
CREATE TABLE IF NOT EXISTS search_rows (
    id        INTEGER PRIMARY KEY,
    entity_id TEXT NOT NULL UNIQUE REFERENCES entities(id) ON DELETE CASCADE
);
DELETE FROM search_rows;
CREATE VIRTUAL TABLE entities_fts USING fts5(entity_id UNINDEXED, title, people, body, doc_text, tokenize='porter unicode61');
CREATE VIRTUAL TABLE entities_trgm USING fts5(entity_id UNINDEXED, title, people, tokenize='trigram');
INSERT INTO search_rows (entity_id) SELECT id FROM entities WHERE deleted_at IS NULL ORDER BY id;
INSERT INTO entities_fts (rowid, entity_id, title, people, body, doc_text)
	SELECT s.id, e.id, e.title, ` + FTSPeople + `, COALESCE(e.body, ''), COALESCE(ft.text, '')
	FROM search_rows s JOIN entities e ON e.id = s.entity_id LEFT JOIN file_texts ft ON ft.entity_id = e.id;
INSERT INTO entities_trgm (rowid, entity_id, title, people) SELECT rowid, entity_id, title, people FROM entities_fts;
`
