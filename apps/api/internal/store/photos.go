package store

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const photoTaken = `COALESCE(NULLIF(json_extract(e.metadata, '$.taken_at'), ''), e.created_at)`

const isPhoto = `e.type = 'file' AND e.deleted_at IS NULL AND json_extract(e.metadata, '$.kind') IN ('image', 'video')`

const inFolders = ` WHERE ` + isPhoto + ` AND e.parent_id IN (SELECT value FROM json_each(?)) AND `

const fromPhotos = ` FROM entities e INDEXED BY idx_entities_photos` + inFolders

const photoColumns = `SELECT ` + entityColumns + `, ` + photoTaken

type Photo struct {
	domain.Entity
	TakenAt string
}

type PhotoFilter struct {
	Folders   []uuid.UUID
	Favourite bool
	Taken     Span
	Before    string
	BeforeID  string
	Limit     int
}

type Span struct{ From, To time.Time }

func (s Span) MarshalJSON() ([]byte, error) {
	return json.Marshal([]string{domain.Timestamp(s.From), domain.Timestamp(s.To)})
}

func jsonList[T any](list []T) (string, error) {
	if list == nil {
		list = []T{}
	}
	b, err := json.Marshal(list)
	return string(b), err
}

func (q *Queries) chosenPhotos(f PhotoFilter) (string, []any, error) {
	folders, err := jsonList(f.Folders)
	query, args := fromPhotos+q.sees("e"), []any{folders}
	if f.Favourite {
		query = ` FROM entities e INDEXED BY idx_entities_favourites` + inFolders + q.sees("e") + ` AND json_extract(e.properties, '$.favourite') = 1`
	}
	if !f.Taken.From.IsZero() {
		query += ` AND ` + photoTaken + ` >= ? AND ` + photoTaken + ` < ?`
		args = append(args, domain.Timestamp(f.Taken.From), domain.Timestamp(f.Taken.To))
	}
	return query, args, err
}

func (q *Queries) Photos(ctx context.Context, f PhotoFilter) ([]Photo, error) {
	query, args, err := q.chosenPhotos(f)
	if err != nil {
		return nil, err
	}
	if f.Before != "" {
		query += ` AND (` + photoTaken + `, e.id) < (?, ?)`
		args = append(args, f.Before, f.BeforeID)
	}
	return q.photos(ctx, photoColumns+query+` ORDER BY `+photoTaken+` DESC, e.id DESC LIMIT ?`, append(args, f.Limit)...)
}

func (q *Queries) CountPhotos(ctx context.Context, f PhotoFilter) (n int, err error) {
	query, args, err := q.chosenPhotos(f)
	if err != nil {
		return 0, err
	}
	err = q.db.QueryRowContext(ctx, `SELECT COUNT(*)`+query, args...).Scan(&n)
	return n, err
}

func (q *Queries) PhotosByMinute(ctx context.Context, f PhotoFilter) (map[string]int, error) {
	query, args, err := q.chosenPhotos(f)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT substr(`+photoTaken+`, 1, 16), COUNT(*)`+query+` GROUP BY 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var minute string
		var n int
		if err := rows.Scan(&minute, &n); err != nil {
			return nil, err
		}
		out[minute] = n
	}
	return out, rows.Err()
}

func (q *Queries) PhotosTakenIn(ctx context.Context, folders []uuid.UUID, spans []Span, atMost int) ([]Photo, error) {
	in, err := jsonList(folders)
	if err != nil {
		return nil, err
	}
	when, err := jsonList(spans)
	if err != nil {
		return nil, err
	}
	return q.photos(ctx, photoColumns+` FROM json_each(?) d CROSS JOIN entities e INDEXED BY idx_entities_photos
		WHERE `+isPhoto+` AND `+photoTaken+` >= json_extract(d.value, '$[0]') AND `+photoTaken+` < json_extract(d.value, '$[1]')
		AND e.parent_id IN (SELECT value FROM json_each(?)) AND `+q.sees("e")+` ORDER BY `+photoTaken+` DESC, e.id DESC LIMIT ?`, when, in, atMost)
}

func (q *Queries) SpansWithPhotos(ctx context.Context, folders []uuid.UUID, spans []Span) ([]int, error) {
	in, err := jsonList(folders)
	if err != nil {
		return nil, err
	}
	when, err := jsonList(spans)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT d.key FROM json_each(?) d WHERE EXISTS (SELECT 1`+fromPhotos+q.sees("e")+`
		AND `+photoTaken+` >= json_extract(d.value, '$[0]') AND `+photoTaken+` < json_extract(d.value, '$[1]')) ORDER BY d.key`, when, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []int
	for rows.Next() {
		var i int
		if err := rows.Scan(&i); err != nil {
			return nil, err
		}
		found = append(found, i)
	}
	return found, rows.Err()
}

type FolderPhotos struct {
	Count  int
	Newest string
}

func (f FolderPhotos) NewestID() (uuid.UUID, bool) {
	_, id, _ := strings.Cut(f.Newest, "|")
	return refID(id)
}

func (q *Queries) PhotosByFolder(ctx context.Context) (map[uuid.UUID]FolderPhotos, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT e.parent_id, COUNT(*), MAX(`+photoTaken+` || '|' || e.id)
		FROM entities e INDEXED BY idx_entities_photos WHERE `+isPhoto+` AND e.parent_id IS NOT NULL AND `+q.seesInScan("e")+` GROUP BY e.parent_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]FolderPhotos{}
	for rows.Next() {
		var folder uuid.UUID
		var f FolderPhotos
		if err := rows.Scan(&folder, &f.Count, &f.Newest); err != nil {
			return nil, err
		}
		out[folder] = f
	}
	return out, rows.Err()
}

type PhotoPrint struct {
	ID          uuid.UUID
	Hash, Looks string
}

func (q *Queries) PhotoPrints(ctx context.Context, folders []uuid.UUID) ([]PhotoPrint, error) {
	in, err := jsonList(folders)
	if err != nil {
		return nil, err
	}
	rows, err := q.db.QueryContext(ctx, `SELECT e.id, COALESCE(json_extract(e.metadata, '$.sha256'), ''), COALESCE(json_extract(e.metadata, '$.dhash'), '')`+
		fromPhotos+`json_extract(e.metadata, '$.kind') = 'image' AND `+q.seesInScan("e")+` ORDER BY `+photoTaken+` DESC, e.id DESC`, in)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PhotoPrint
	for rows.Next() {
		var p PhotoPrint
		if err := rows.Scan(&p.ID, &p.Hash, &p.Looks); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queries) PhotosOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Photo, error) {
	in, err := jsonList(ids)
	if err != nil {
		return nil, err
	}
	list, err := q.photos(ctx, photoColumns+` FROM entities e WHERE e.id IN (SELECT value FROM json_each(?)) AND `+isPhoto+` AND `+q.sees("e"), in)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]Photo, len(list))
	for _, p := range list {
		out[p.ID] = p
	}
	return out, nil
}

func (q *Queries) photos(ctx context.Context, query string, args ...any) ([]Photo, error) {
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Photo{}
	for rows.Next() {
		var p Photo
		e, err := scanEntity(rows, &p.TakenAt)
		if err != nil {
			return nil, err
		}
		p.Entity = *e
		out = append(out, p)
	}
	return out, rows.Err()
}

func (q *Queries) FileFolders(ctx context.Context) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{types: []domain.Type{"file_folder"}, orderBy: `lower(e.title), e.id`})
}
