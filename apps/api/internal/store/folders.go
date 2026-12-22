package store

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

const picturesOfAFolder = 4

func (q *Queries) FoldersIn(ctx context.Context, parent *uuid.UUID) ([]domain.FolderContents, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH RECURSIVE inside(top, id, depth) AS (
			SELECT e.id, e.id, 0 FROM entities e INDEXED BY idx_entities_parent
			WHERE e.parent_id IS ? AND e.type = 'file_folder' AND e.deleted_at IS NULL AND `+q.sees("e")+`
			UNION
			SELECT i.top, e.id, i.depth + 1 FROM inside i JOIN entities e INDEXED BY idx_entities_parent ON e.parent_id = i.id
			WHERE e.type = 'file_folder' AND e.deleted_at IS NULL AND i.depth < 20 AND `+q.sees("e")+`
		)
		SELECT i.top, i.depth,
			CASE i.depth WHEN 0 THEN (SELECT COUNT(*) FROM entities e INDEXED BY idx_entities_parent
				WHERE e.parent_id = i.id AND e.type = 'file' AND e.deleted_at IS NULL AND `+q.sees("e")+`) ELSE 0 END,
			(SELECT json_group_array(json_object('id', p.id, 'version', p.version)) FROM (
				SELECT e.id, e.version FROM entities e INDEXED BY idx_entities_parent
				WHERE e.parent_id = i.id AND e.type = 'file' AND e.deleted_at IS NULL AND json_type(e.metadata, '$.thumb') = 'text' AND `+q.sees("e")+`
				ORDER BY e.rowid DESC LIMIT ?) p)
		FROM inside i ORDER BY i.top, i.depth, i.id`, optID(parent), picturesOfAFolder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FolderContents{}
	for rows.Next() {
		var top uuid.UUID
		var depth, files int
		var found sql.RawBytes
		if err := rows.Scan(&top, &depth, &files, &found); err != nil {
			return nil, err
		}
		if depth == 0 {
			out = append(out, domain.FolderContents{ID: top, Files: files, Pictures: []domain.Picture{}})
		}
		var pictures []domain.Picture
		if err := json.Unmarshal(found, &pictures); err != nil {
			return nil, err
		}
		folder := &out[len(out)-1]
		folder.Pictures = append(folder.Pictures, pictures[:min(len(pictures), picturesOfAFolder-len(folder.Pictures))]...)
	}
	return out, rows.Err()
}
