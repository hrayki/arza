package store

import (
	"context"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Queries) TitlesInProgress(ctx context.Context) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types: []domain.Type{domain.TypeMovie, domain.TypeBook, domain.TypeGame},
		cond:  `json_extract(e.properties, '$.status') = 'in_progress'`,
	})
}

func (q *Queries) ArticlesToRead(ctx context.Context, limit int) ([]domain.EntitySummary, error) {
	return q.queryEntities(ctx, entityQuery{
		types:   []domain.Type{domain.TypeArticle},
		cond:    `COALESCE(json_extract(e.properties, '$.status'), 'want') IN ('want', 'in_progress')`,
		orderBy: `COALESCE(json_extract(e.properties, '$.status'), '') != 'in_progress', e.id DESC`,
		limit:   limit,
	})
}

func (q *Queries) NewestFiles(ctx context.Context, limit int) ([]domain.EntitySummary, error) {
	return q.scanSummaries(ctx, `SELECT `+summaryColumns+` FROM entities e INDEXED BY idx_entities_files_added
		WHERE e.type = 'file' AND e.deleted_at IS NULL AND COALESCE(json_extract(e.metadata, '$.kind'), '') NOT IN ('image', 'video', 'audio')
		AND `+q.sees("e")+` ORDER BY e.id DESC LIMIT ?`, limit)
}

func (q *Queries) HoldsAnything(ctx context.Context) (held bool, err error) {
	err = q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entities e
		WHERE e.deleted_at IS NULL AND json_extract(e.metadata, '$.builtin') IS NULL AND `+q.sees("e")+`)`).Scan(&held)
	return held, err
}
