package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const uploadColumns = `SELECT id, name, mime, size, chunk_size, folder_id, key, store_upload, parts_json, created_at, expires_at, file_id FROM uploads WHERE `

func (q *Tx) InsertUpload(ctx context.Context, u *domain.Upload) error {
	var folder any
	if u.FolderID != nil {
		if err := q.reach(ctx, *u.FolderID); err != nil {
			return err
		}
		folder = u.FolderID.String()
	}
	parts, err := json.Marshal(u.Parts)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO uploads (id, name, mime, size, chunk_size, folder_id, key, store_upload, parts_json, created_at, expires_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID.String(), u.Name, u.Mime, u.Size, u.ChunkSize, folder, u.Key, u.StoreUpload, string(parts),
		domain.Timestamp(u.CreatedAt), domain.Timestamp(u.ExpiresAt))
	return err
}

func (q *Queries) uploads(ctx context.Context, where string, args ...any) ([]domain.Upload, error) {
	rows, err := q.db.QueryContext(ctx, uploadColumns+where+` AND (folder_id IS NULL OR `+q.seesID("folder_id")+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Upload
	for rows.Next() {
		var u domain.Upload
		var parts, created, expires string
		var folder, file sql.NullString
		if err := rows.Scan(&u.ID, &u.Name, &u.Mime, &u.Size, &u.ChunkSize, &folder, &u.Key, &u.StoreUpload, &parts, &created, &expires, &file); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(parts), &u.Parts); err != nil {
			return nil, fmt.Errorf("parts of upload %s: %w", u.ID, err)
		}
		u.FolderID, u.CreatedAt, u.ExpiresAt, u.FileID = parseOptID(folder), parseTime(created), parseTime(expires), parseOptID(file)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (q *Queries) GetUpload(ctx context.Context, id uuid.UUID) (*domain.Upload, error) {
	found, err := q.uploads(ctx, `id = ?`, id.String())
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return &found[0], nil
}

func (q *Admin) ExpiredUploads(ctx context.Context, now time.Time) ([]domain.Upload, error) {
	return q.uploads(ctx, `expires_at < ?`, domain.Timestamp(now))
}

func (q *Tx) RecordUploadPart(ctx context.Context, id uuid.UUID, part int, etag string, expires time.Time) error {
	if _, err := q.GetUpload(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE uploads SET parts_json = json_set(parts_json, '$."' || ? || '"', ?), expires_at = ? WHERE id = ?`,
		part, etag, domain.Timestamp(expires), id.String())
	return err
}

func (q *Tx) UploadBecame(ctx context.Context, id, file uuid.UUID) error {
	if _, err := q.GetUpload(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `UPDATE uploads SET file_id = ? WHERE id = ?`, file.String(), id.String())
	return err
}

func (q *Tx) DeleteUpload(ctx context.Context, id uuid.UUID) error {
	if _, err := q.GetUpload(ctx, id); err != nil {
		return err
	}
	_, err := q.db.ExecContext(ctx, `DELETE FROM uploads WHERE id = ?`, id.String())
	return err
}

func (q *Admin) PurgeUpload(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	res, err := q.db.ExecContext(ctx, `DELETE FROM uploads WHERE id = ? AND expires_at < ?`, id.String(), domain.Timestamp(now))
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (q *Admin) UploadsInStore(ctx context.Context) (map[string]bool, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT store_upload FROM uploads WHERE file_id IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}
