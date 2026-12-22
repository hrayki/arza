package store

import (
	"context"
	"encoding/json"
)

func (q *Queries) GetSettings(ctx context.Context) (map[string]any, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT key, value_json FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]any{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		var val any
		if json.Unmarshal([]byte(v), &val) == nil {
			out[k] = val
		}
	}
	return out, rows.Err()
}

func (q *Tx) SetSetting(ctx context.Context, key string, value any) error {
	if value == nil {
		_, err := q.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key)
		return err
	}
	b, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO settings (key, value_json) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json`, key, string(b))
	return err
}
