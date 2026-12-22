package store

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (q *Tx) Record(ctx context.Context, entityID *uuid.UUID, action domain.Action, changes domain.Changes) error {
	var eid any
	if entityID != nil {
		eid = entityID.String()
	}
	raw, err := objectJSON(domain.Fields(changes))
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx,
		`INSERT INTO activity (id, entity_id, actor_kind, actor_id, actor_label, action, changes_json, created_at)
		 VALUES (?1, ?2, ?3, ?4, ?5, ?6,
			CASE WHEN EXISTS (SELECT 1 FROM entities e WHERE e.id = ?2 AND NOT `+isOpen("e")+`) THEN json_set(?7, '$.locked', json('true')) ELSE ?7 END, ?8)`,
		domain.NewID().String(), eid, string(q.who.Actor.Kind), q.who.Actor.ID, q.who.Actor.Label, action, raw, domain.Timestamp(time.Now()))
	return err
}

func (q *Queries) seesActivity() string {
	if q.who.SeesLocked() {
		return "1"
	}
	cond := `a.action != '` + string(domain.ActionFetched) + `' AND (a.entity_id IS NULL OR ` + q.seesID("a.entity_id") + `)`
	for _, path := range []string{"$.target", "$.before.parent_id", "$.after.parent_id"} {
		id := `json_extract(a.changes_json, '` + path + `')`
		cond += ` AND (` + id + ` IS NULL OR ` + q.seesID(id) + `)`
	}
	for _, path := range []string{"$.locked", "$.before.locked", "$.after.locked"} {
		cond += ` AND NOT COALESCE(json_extract(a.changes_json, '` + path + `'), 0)`
	}
	return cond
}

const activityColumns = `SELECT a.id, a.entity_id, a.actor_kind, a.actor_id, a.actor_label, a.action, a.changes_json, a.undone_at, a.created_at`

func scanActivity(rows *sql.Rows, a *domain.Activity) error {
	var changes, created string
	var entity, undone sql.NullString
	if err := rows.Scan(&a.ID, &entity, &a.ActorKind, &a.ActorID, &a.ActorLabel, &a.Action, &changes, &undone, &created); err != nil {
		return err
	}
	a.EntityID, a.Changes = parseOptID(entity), parseJSONMap(changes)
	a.UndoneAt, a.CreatedAt = parseOptTime(undone), parseTime(created)
	return nil
}

func (q *Queries) activity(ctx context.Context, index, where, rest string, args ...any) ([]domain.Activity, error) {
	rows, err := q.db.QueryContext(ctx, activityColumns+` FROM activity a `+index+` WHERE `+where+` AND `+q.seesActivity()+` `+rest, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Activity{}
	for rows.Next() {
		var a domain.Activity
		if err := scanActivity(rows, &a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return out, q.withoutHiddenMentions(ctx, out)
}

func (q *Queries) withoutHiddenMentions(ctx context.Context, list []domain.Activity) error {
	if q.who.SeesLocked() {
		return nil
	}
	var ids []uuid.UUID
	for i := range list {
		mentions(&list[i], func(id uuid.UUID) bool {
			ids = append(ids, id)
			return true
		})
	}
	seen, err := q.visible(ctx, ids)
	if err != nil {
		return err
	}
	for i := range list {
		mentions(&list[i], func(id uuid.UUID) bool { return seen[id] })
	}
	return nil
}

func mentions(a *domain.Activity, keep func(id uuid.UUID) bool) {
	for key, v := range a.Changes {
		switch v := v.(type) {
		case []any:
			a.Changes[key] = slices.DeleteFunc(v, func(item any) bool {
				if m, ok := item.(map[string]any); ok {
					item = m["id"]
				}
				id, ok := refID(item)
				return ok && !keep(id)
			})
		case map[string]any:
			props, _ := v["properties"].(map[string]any)
			for name, value := range props {
				if id, ok := refID(value); ok && !keep(id) {
					if key == "before" {
						a.Withhold(name, value)
					}
					delete(props, name)
				}
			}
		}
	}
}

func (q *Queries) ListActivity(ctx context.Context, entityID *uuid.UUID, action domain.Action, limit, offset int) ([]domain.Activity, error) {
	if limit <= 0 {
		limit = 50
	}
	index, where, args := `INDEXED BY idx_activity_time`, `1`, []any{}
	if entityID != nil {
		index, where, args = `INDEXED BY idx_activity_entity`, `a.entity_id = ?`, []any{entityID.String()}
	}
	if action != "" {
		where += ` AND a.action = ? AND a.undone_at IS NULL`
		args = append(args, action)
	}
	args = append(args, min(limit, 200), max(0, offset))
	return q.activity(ctx, index, where, `ORDER BY a.created_at DESC, a.id DESC LIMIT ? OFFSET ?`, args...)
}

func (q *Queries) GetActivity(ctx context.Context, id uuid.UUID) (*domain.Activity, error) {
	found, err := q.activity(ctx, ``, `a.id = ?`, ``, id.String())
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, domain.ErrNotFound
	}
	return &found[0], nil
}

func (q *Queries) NextEdit(ctx context.Context, of *domain.Activity) (*domain.Activity, error) {
	found, err := q.activity(ctx, `INDEXED BY idx_activity_entity`,
		`a.entity_id = ? AND a.action = ? AND json_type(a.changes_json, '$.before') = 'object' AND (a.created_at, a.id) > (?, ?)`,
		`ORDER BY a.created_at, a.id LIMIT 1`, optID(of.EntityID), domain.ActionUpdated, domain.Timestamp(of.CreatedAt), of.ID.String())
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (q *Queries) LatestActivity(ctx context.Context, entityID uuid.UUID) (*domain.Activity, error) {
	found, err := q.activity(ctx, `INDEXED BY idx_activity_entity`, `a.entity_id = ?`, `ORDER BY a.created_at DESC, a.id DESC LIMIT 1`, entityID.String())
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

func (q *Queries) UndoneSince(ctx context.Context, entityID uuid.UUID, since time.Time) (undone bool, err error) {
	err = q.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM activity a WHERE a.entity_id = ? AND a.undone_at >= ? AND `+q.seesActivity()+`)`,
		entityID.String(), domain.Timestamp(since)).Scan(&undone)
	return undone, err
}

func (q *Tx) RenewActivity(ctx context.Context, id uuid.UUID, title string) error {
	_, err := q.db.ExecContext(ctx, `UPDATE activity AS a SET changes_json = json_set(a.changes_json, '$.title', ?), created_at = ?
		WHERE a.id = ? AND `+q.seesActivity(), title, domain.Timestamp(time.Now()), id.String())
	return err
}

func (a *Admin) AsMakerOf(ctx context.Context, id uuid.UUID) (*Tx, error) {
	maker := domain.Server
	err := a.db.QueryRowContext(ctx, `SELECT actor_kind, actor_id, actor_label FROM activity WHERE entity_id = ? AND action = ? ORDER BY created_at, id LIMIT 1`,
		id.String(), domain.ActionCreated).Scan(&maker.Actor.Kind, &maker.Actor.ID, &maker.Actor.Label)
	if err != nil && !isNoRows(err) {
		return nil, err
	}
	return a.As(maker), nil
}

func (q *Tx) MarkActivityUndone(ctx context.Context, id uuid.UUID) error {
	_, err := q.db.ExecContext(ctx, `UPDATE activity SET undone_at = ? WHERE id = ?`, domain.Timestamp(time.Now()), id.String())
	return err
}
