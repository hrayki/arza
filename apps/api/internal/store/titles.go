package store

import (
	"context"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type EpisodeKeys struct {
	Provider map[string]bool
	Numbered map[[2]int]bool
	Highest  int
}

func (q *Queries) EpisodeKeys(ctx context.Context, parentID uuid.UUID) (*EpisodeKeys, error) {
	rows, err := q.db.QueryContext(ctx,
		`SELECT COALESCE(json_extract(e.metadata, '$.provider_id'), ''), COALESCE(json_extract(e.properties, '$.season'), 0),
			COALESCE(json_extract(e.properties, '$.number'), 0), e.deleted_at IS NOT NULL
		 FROM entities e WHERE e.parent_id = ?1 AND e.type = 'episode' AND `+q.seesID("e.parent_id")+`
		 UNION ALL
		 SELECT r.value, 0, 0, 1 FROM entities e, json_each(e.metadata, '$.removed_episodes') r WHERE e.id = ?1 AND `+q.sees("e"), parentID.String())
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

type ArticleBody struct {
	Article domain.EntitySummary
	Body    string
}

func (q *Queries) ArticlesWithQuotes(ctx context.Context) ([]ArticleBody, error) {
	from, args := q.matching(entityQuery{types: []domain.Type{domain.TypeArticle}, cond: `e.body LIKE '%>%'`})
	rows, err := q.db.QueryContext(ctx, `SELECT `+summaryColumns+`, e.body`+from+` ORDER BY e.created_at DESC, e.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ArticleBody{}
	for rows.Next() {
		var body string
		article, err := scanSummary(rows, &body)
		if err != nil {
			return nil, err
		}
		out = append(out, ArticleBody{Article: article, Body: body})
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
