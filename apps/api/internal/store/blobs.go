package store

import (
	"context"
	"encoding/json"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Admin) BlobsOf(ctx context.Context, files []uuid.UUID) (map[string]bool, error) {
	in, err := jsonList(files)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx,
		`SELECT json_array(json_extract(metadata, '$.key'), json_extract(metadata, '$.thumb'), json_extract(metadata, '$.preview')),
			COALESCE(json_extract(metadata, '$.versions'), '[]') FROM entities WHERE id IN (SELECT value FROM json_each(?1))
		 UNION ALL
		 SELECT json_array(json_extract(metadata, '$.thumb')), '[]' FROM entities
			WHERE type = 'track' AND json_extract(properties, '$.file') IN (SELECT value FROM json_each(?1))
		 UNION ALL
		 SELECT json_array(key), '[]' FROM uploads WHERE file_id IS NULL AND id IN (SELECT value FROM json_each(?1))`, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var lists [2]string
		if err := rows.Scan(&lists[0], &lists[1]); err != nil {
			return nil, err
		}
		for _, list := range lists {
			var keys []any
			if err := json.Unmarshal([]byte(list), &keys); err != nil {
				return nil, err
			}
			for _, k := range keys {
				if key, ok := k.(string); ok {
					used[key] = true
				}
			}
		}
	}
	return used, rows.Err()
}

var coverKey = regexp.MustCompile("[0-9a-f]{40}-[sl][.]jpg")

func (q *Admin) CoversInUse(ctx context.Context) (map[string]bool, error) {
	return coversInUse(ctx, q.db)
}

func coversInUse(ctx context.Context, d DBTX) (map[string]bool, error) {
	rows, err := d.QueryContext(ctx,
		`SELECT metadata FROM entities WHERE metadata LIKE '%-_.jpg"%'
		 UNION ALL SELECT changes_json FROM activity WHERE changes_json LIKE '%-_.jpg"%'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var text string
		if err := rows.Scan(&text); err != nil {
			return nil, err
		}
		for _, key := range coverKey.FindAllString(text, -1) {
			used[key] = true
		}
	}
	return used, rows.Err()
}

func (q *Admin) StrayBlobs(ctx context.Context, found []string, now, since time.Time) (due []string, err error) {
	list, err := jsonList(found)
	if err != nil {
		return nil, err
	}
	if _, err := q.db.ExecContext(ctx, `DELETE FROM stray_blobs WHERE key NOT IN (SELECT value FROM json_each(?))`, list); err != nil {
		return nil, err
	}
	if _, err := q.db.ExecContext(ctx, `INSERT INTO stray_blobs (key, found_at) SELECT value, ? FROM json_each(?) WHERE 1 ON CONFLICT DO NOTHING`,
		domain.Timestamp(now), list); err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT key FROM stray_blobs WHERE found_at < ? ORDER BY key`, domain.Timestamp(since))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		due = append(due, key)
	}
	return due, rows.Err()
}
