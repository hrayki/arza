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

type PhotoFilter struct {
	RootID        uuid.UUID
	AlbumID       *uuid.UUID
	Loose         bool
	Favourite     bool
	Year          int
	BeforeTakenAt string
	BeforeID      string
	ExcludeLocked bool
	Limit         int
}

type PhotoRow struct {
	ID         uuid.UUID
	Title      string
	ParentID   *uuid.UUID
	Properties map[string]any
	Metadata   map[string]any
	Locked     bool
	TakenAt    string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

type PhotoAlbumRow struct {
	ID       uuid.UUID
	Title    string
	ParentID *uuid.UUID
	Count    int
	CoverID  *uuid.UUID
	CoverKey string
}

const photoTakenExpr = `COALESCE(NULLIF(json_extract(e.metadata, '$.taken_at'), ''), e.created_at)`

func photoTreeCTE(excludeLocked bool) string {
	cte := `WITH RECURSIVE photo_folders(id) AS (
		SELECT ?
		UNION
		SELECT f.id FROM entities f JOIN photo_folders pf ON f.parent_id = pf.id
		WHERE f.type = 'file_folder' AND f.deleted_at IS NULL
	)`
	if excludeLocked {
		cte += `, locked_tree(id) AS (
		SELECT id FROM entities WHERE locked = 1 AND deleted_at IS NULL
		UNION
		SELECT e.id FROM entities e JOIN locked_tree lt ON e.parent_id = lt.id WHERE e.deleted_at IS NULL
	)`
	}
	return cte + " "
}

func (q *Queries) ListPhotos(ctx context.Context, f PhotoFilter) ([]PhotoRow, int, error) {
	baseFolder := f.RootID
	if f.AlbumID != nil {
		baseFolder = *f.AlbumID
	}
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	buildWhere := func(withCursor bool) (string, []any) {
		args := []any{baseFolder.String()}
		conds := []string{
			`e.type = 'file'`,
			`e.deleted_at IS NULL`,
			`json_extract(e.metadata, '$.kind') IN ('image', 'video')`,
		}
		if f.Loose {
			conds = append(conds, `e.parent_id = ?`)
			args = append(args, baseFolder.String())
		} else {
			conds = append(conds, `e.parent_id IN (SELECT id FROM photo_folders)`)
		}
		if f.ExcludeLocked {
			conds = append(conds, `e.id NOT IN (SELECT id FROM locked_tree)`)
		}
		if f.Favourite {
			conds = append(conds, `json_extract(e.properties, '$.favourite') = 1`)
		}
		if f.Year > 0 {
			conds = append(conds, fmt.Sprintf(`substr(%s, 1, 4) = ?`, photoTakenExpr))
			args = append(args, fmt.Sprintf("%04d", f.Year))
		}
		if withCursor && f.BeforeTakenAt != "" {
			if f.BeforeID != "" {
				conds = append(conds, fmt.Sprintf(`(%s < ? OR (%s = ? AND e.id < ?))`, photoTakenExpr, photoTakenExpr))
				args = append(args, f.BeforeTakenAt, f.BeforeTakenAt, f.BeforeID)
			} else {
				conds = append(conds, fmt.Sprintf(`%s < ?`, photoTakenExpr))
				args = append(args, f.BeforeTakenAt)
			}
		}
		return " WHERE " + strings.Join(conds, " AND "), args
	}

	countWhere, countArgs := buildWhere(false)
	var total int
	if err := q.db.QueryRowContext(ctx, photoTreeCTE(f.ExcludeLocked)+`SELECT COUNT(*) FROM entities e`+countWhere, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}

	pageWhere, pageArgs := buildWhere(true)
	pageArgs = append(pageArgs, limit)
	query := photoTreeCTE(f.ExcludeLocked) +
		`SELECT e.id, e.title, e.parent_id, e.properties, e.metadata, e.locked, ` + photoTakenExpr + ` AS taken_at, e.created_at, e.updated_at
		 FROM entities e` + pageWhere + ` ORDER BY taken_at DESC, e.id DESC LIMIT ?`
	rows, err := q.db.QueryContext(ctx, query, pageArgs...)
	if err != nil {
		return nil, 0, err
	}
	items, err := scanPhotoRows(rows)
	return items, total, err
}

func (q *Queries) PhotosOnThisDay(ctx context.Context, rootID uuid.UUID, monthDay string, beforeYear int, excludeLocked bool) ([]PhotoRow, error) {
	query := photoTreeCTE(excludeLocked) +
		`SELECT e.id, e.title, e.parent_id, e.properties, e.metadata, e.locked, ` + photoTakenExpr + ` AS taken_at, e.created_at, e.updated_at
		 FROM entities e
		 WHERE e.type = 'file' AND e.deleted_at IS NULL
		   AND json_extract(e.metadata, '$.kind') IN ('image', 'video')
		   AND e.parent_id IN (SELECT id FROM photo_folders)
		   AND substr(` + photoTakenExpr + `, 6, 5) = ?
		   AND CAST(substr(` + photoTakenExpr + `, 1, 4) AS INTEGER) < ?`
	if excludeLocked {
		query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	query += ` ORDER BY taken_at DESC, e.id DESC LIMIT 60`
	rows, err := q.db.QueryContext(ctx, query, rootID.String(), monthDay, beforeYear)
	if err != nil {
		return nil, err
	}
	return scanPhotoRows(rows)
}

func (q *Queries) PhotoYears(ctx context.Context, rootID uuid.UUID, excludeLocked bool) ([]int, error) {
	query := photoTreeCTE(excludeLocked) +
		`SELECT DISTINCT CAST(substr(` + photoTakenExpr + `, 1, 4) AS INTEGER) AS yr
		 FROM entities e
		 WHERE e.type = 'file' AND e.deleted_at IS NULL
		   AND json_extract(e.metadata, '$.kind') IN ('image', 'video')
		   AND e.parent_id IN (SELECT id FROM photo_folders)`
	if excludeLocked {
		query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	query += ` ORDER BY yr DESC`
	rows, err := q.db.QueryContext(ctx, query, rootID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []int{}
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			return nil, err
		}
		if y > 1900 {
			out = append(out, y)
		}
	}
	return out, rows.Err()
}

func (q *Queries) PhotoAlbums(ctx context.Context, rootID uuid.UUID, excludeLocked bool) ([]PhotoAlbumRow, error) {
	cte := photoTreeCTE(excludeLocked)
	folderQuery := cte + `SELECT e.id, e.title, e.parent_id FROM entities e
		WHERE e.id IN (SELECT id FROM photo_folders) AND e.id != ? AND e.deleted_at IS NULL`
	if excludeLocked {
		folderQuery += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	folderQuery += ` ORDER BY lower(e.title), e.id`
	rows, err := q.db.QueryContext(ctx, folderQuery, rootID.String(), rootID.String())
	if err != nil {
		return nil, err
	}
	type folder struct {
		id       uuid.UUID
		title    string
		parentID *uuid.UUID
	}
	var folders []folder
	for rows.Next() {
		var idStr, title string
		var parentStr sql.NullString
		if err := rows.Scan(&idStr, &title, &parentStr); err != nil {
			rows.Close()
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		var pid *uuid.UUID
		if parentStr.Valid && parentStr.String != "" {
			p, _ := uuid.Parse(parentStr.String)
			pid = &p
		}
		folders = append(folders, folder{id: id, title: title, parentID: pid})
	}
	rows.Close()

	out := make([]PhotoAlbumRow, 0, len(folders))
	for _, f := range folders {
		var cnt int
		var coverIDStr, coverThumb sql.NullString
		sub := photoTreeCTE(excludeLocked) + `
			SELECT COUNT(*),
			       (SELECT e2.id FROM entities e2
			        WHERE e2.type = 'file' AND e2.deleted_at IS NULL
			          AND json_extract(e2.metadata, '$.kind') IN ('image', 'video')
			          AND e2.parent_id IN (SELECT id FROM photo_folders)` + lockedClause(excludeLocked, "e2") + `
			        ORDER BY COALESCE(NULLIF(json_extract(e2.metadata, '$.taken_at'), ''), e2.created_at) DESC, e2.id DESC LIMIT 1),
			       (SELECT COALESCE(json_extract(e2.metadata, '$.thumb'), '') FROM entities e2
			        WHERE e2.type = 'file' AND e2.deleted_at IS NULL
			          AND json_extract(e2.metadata, '$.kind') IN ('image', 'video')
			          AND e2.parent_id IN (SELECT id FROM photo_folders)` + lockedClause(excludeLocked, "e2") + `
			        ORDER BY COALESCE(NULLIF(json_extract(e2.metadata, '$.taken_at'), ''), e2.created_at) DESC, e2.id DESC LIMIT 1)
			FROM entities e
			WHERE e.type = 'file' AND e.deleted_at IS NULL
			  AND json_extract(e.metadata, '$.kind') IN ('image', 'video')
			  AND e.parent_id IN (SELECT id FROM photo_folders)` + lockedClause(excludeLocked, "e")
		if err := q.db.QueryRowContext(ctx, sub, f.id.String()).Scan(&cnt, &coverIDStr, &coverThumb); err != nil {
			return nil, err
		}
		row := PhotoAlbumRow{ID: f.id, Title: f.title, ParentID: f.parentID, Count: cnt, CoverKey: coverThumb.String}
		if coverIDStr.Valid && coverIDStr.String != "" {
			if cid, err := uuid.Parse(coverIDStr.String); err == nil {
				row.CoverID = &cid
			}
		}
		out = append(out, row)
	}
	return out, nil
}

func lockedClause(excludeLocked bool, alias string) string {
	if !excludeLocked {
		return ""
	}
	return fmt.Sprintf(` AND %s.id NOT IN (SELECT id FROM locked_tree)`, alias)
}

func (q *Queries) AllPhotoImages(ctx context.Context, rootID uuid.UUID, excludeLocked bool) ([]PhotoRow, error) {
	query := photoTreeCTE(excludeLocked) +
		`SELECT e.id, e.title, e.parent_id, e.properties, e.metadata, e.locked, ` + photoTakenExpr + ` AS taken_at, e.created_at, e.updated_at
		 FROM entities e
		 WHERE e.type = 'file' AND e.deleted_at IS NULL
		   AND json_extract(e.metadata, '$.kind') = 'image'
		   AND e.parent_id IN (SELECT id FROM photo_folders)`
	if excludeLocked {
		query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	query += ` ORDER BY taken_at DESC, e.id DESC`
	rows, err := q.db.QueryContext(ctx, query, rootID.String())
	if err != nil {
		return nil, err
	}
	return scanPhotoRows(rows)
}

func scanPhotoRows(rows *sql.Rows) ([]PhotoRow, error) {
	defer rows.Close()
	out := []PhotoRow{}
	for rows.Next() {
		var idStr, title, propsJSON, mdJSON, takenAt, created, updated string
		var parentStr sql.NullString
		var locked int
		if err := rows.Scan(&idStr, &title, &parentStr, &propsJSON, &mdJSON, &locked, &takenAt, &created, &updated); err != nil {
			return nil, err
		}
		id, _ := uuid.Parse(idStr)
		var pid *uuid.UUID
		if parentStr.Valid && parentStr.String != "" {
			p, _ := uuid.Parse(parentStr.String)
			pid = &p
		}
		out = append(out, PhotoRow{
			ID:         id,
			Title:      title,
			ParentID:   pid,
			Properties: parseJSONMap(propsJSON),
			Metadata:   parseJSONMap(mdJSON),
			Locked:     locked != 0,
			TakenAt:    takenAt,
			CreatedAt:  parseTime(created),
			UpdatedAt:  parseTime(updated),
		})
	}
	return out, rows.Err()
}

func (q *Queries) ListBacklinks(ctx context.Context, targetID uuid.UUID, excludeLocked bool) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		excludeLocked: excludeLocked,
		cond:          `e.id != ? AND e.body LIKE ?`,
		args:          []any{targetID.String(), "%arza:" + targetID.String() + "%"},
		limit:         100,
	})
}

func (q *Queries) ListTrash(ctx context.Context, types []string, excludeLocked bool, limit, offset int) ([]domain.EntitySummary, error) {
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	query := ""
	if excludeLocked {
		query = `WITH RECURSIVE locked_tree(id) AS (
			SELECT id FROM entities WHERE locked = 1
			UNION
			SELECT e.id FROM entities e JOIN locked_tree lt ON e.parent_id = lt.id
		) `
	}
	query += `SELECT e.id, e.type, e.title, e.parent_id, e.properties, e.metadata, e.locked, e.updated_at FROM entities e WHERE e.deleted_at IS NOT NULL`
	var args []any
	if len(types) > 0 {
		query += ` AND e.type IN (?` + strings.Repeat(",?", len(types)-1) + `)`
		for _, t := range types {
			args = append(args, t)
		}
	}
	if excludeLocked {
		query += ` AND e.id NOT IN (SELECT id FROM locked_tree)`
	}
	query += ` ORDER BY e.deleted_at DESC, e.id DESC LIMIT ? OFFSET ?`
	args = append(args, limit, max(0, offset))
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return q.scanSummaries(ctx, rows, false, nil)
}

func (q *Queries) PinnedNotes(ctx context.Context, excludeLocked bool) ([]domain.Entity, error) {
	summaries, err := q.queryEntities(ctx, entityQuery{
		types:         []string{"note"},
		excludeLocked: excludeLocked,
		cond:          `json_extract(e.properties, '$.pinned') = 1`,
		limit:         20,
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Entity, 0, len(summaries))
	for _, s := range summaries {
		e, err := q.GetEntity(ctx, s.ID, false)
		if err == nil {
			out = append(out, *e)
		}
	}
	return out, nil
}

func (q *Queries) ChildEpisodes(ctx context.Context, parentID uuid.UUID) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types:   []string{"episode"},
		cond:    `e.parent_id = ?`,
		args:    []any{parentID.String()},
		orderBy: `COALESCE(json_extract(e.properties, '$.season'), 0) ASC, COALESCE(json_extract(e.properties, '$.number'), 0) ASC, e.created_at ASC`,
	})
}
