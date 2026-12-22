package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type linkBefore struct {
	Label    string   `json:"label"`
	Position *float64 `json:"position"`
}

func (s *Service) LinkEntities(ctx context.Context, sourceID, targetID uuid.UUID, label string) error {
	var src *domain.Entity
	err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		src, err = linkEntities(ctx, tx, sourceID, targetID, label)
		return err
	})
	if err != nil {
		return err
	}
	s.publish(src.Type, sourceID, nil, live.Updated)
	return nil
}

func linkEntities(ctx context.Context, tx *store.Tx, sourceID, targetID uuid.UUID, label string) (*domain.Entity, error) {
	if sourceID == targetID {
		return nil, domain.Invalid("target_id", "an item can't be linked to itself")
	}
	end := func(field string, id uuid.UUID) (*domain.Entity, error) {
		e, err := tx.GetEntity(ctx, id, false)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.Invalid(field, "no item with id %s", id)
		}
		return e, err
	}
	src, err := end("source_id", sourceID)
	if err != nil {
		return nil, err
	}
	dst, err := end("target_id", targetID)
	if err != nil {
		return nil, err
	}
	return src, setLink(ctx, tx, src, dst, domain.RelationAttachedTo, label, nil)
}

func setLink(ctx context.Context, tx *store.Tx, src, dst *domain.Entity, relType domain.RelationType, label string, position *float64) error {
	changes := subject(src)
	changes.Target, changes.TargetTitle, changes.Relation, changes.Label = dst.ID.String(), dst.Title, relType, label
	if before, err := tx.GetRelation(ctx, src.ID, dst.ID, relType); err == nil {
		changes.Before = linkBefore{Label: before.Label, Position: before.Position}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err := tx.UpsertRelation(ctx, src.ID, dst.ID, relType, label, position); err != nil {
		return err
	}
	return tx.Record(ctx, &src.ID, domain.ActionLinked, changes)
}

func removeLink(ctx context.Context, tx *store.Tx, src *domain.Entity, target uuid.UUID, relType domain.RelationType) error {
	before, err := tx.GetRelation(ctx, src.ID, target, relType)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if err := tx.DeleteRelation(ctx, src.ID, target, relType); err != nil {
		return err
	}
	changes := subject(src)
	changes.Target, changes.Relation, changes.Label, changes.Position = target.String(), relType, before.Label, before.Position
	return tx.Record(ctx, &src.ID, domain.ActionUnlinked, changes)
}

func isPlainLink(r domain.Relation) bool {
	return r.Type != domain.RelationInSeries && r.Type != domain.RelationInPlaylist
}

func (s *Service) UnlinkEntities(ctx context.Context, sourceID, targetID uuid.UUID) (bool, error) {
	var src *domain.Entity
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		rels, err := tx.ListRelations(ctx, sourceID)
		if err != nil {
			return err
		}
		for _, r := range rels {
			if r.SourceID != sourceID || r.TargetID != targetID || !isPlainLink(r) {
				continue
			}
			if src, err = tx.GetEntity(ctx, sourceID, true); err != nil {
				return err
			}
			if err := removeLink(ctx, tx, src, targetID, r.Type); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || src == nil {
		return false, err
	}
	s.publish(src.Type, sourceID, nil, live.Updated)
	return true, nil
}

func undoLink(ctx context.Context, tx *store.Tx, src *domain.Entity, act *domain.Activity) error {
	changes := domain.Read[domain.Changes](act.Changes)
	target, err := uuid.Parse(changes.Target)
	if err != nil {
		return errCannotUndo
	}
	was, existed := linkBefore{Label: changes.Label, Position: changes.Position}, act.Action == domain.ActionUnlinked
	if before, ok := changes.Before.(map[string]any); ok {
		was, existed = domain.Read[linkBefore](before), true
	}
	if !existed {
		return removeLink(ctx, tx, src, target, changes.Relation)
	}
	dst, err := tx.GetEntity(ctx, target, true)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Invalid("id", "the linked item no longer exists")
	} else if err != nil {
		return err
	}
	return setLink(ctx, tx, src, dst, changes.Relation, was.Label, was.Position)
}

func (s *Service) ListRelations(ctx context.Context, entityID uuid.UUID) ([]domain.Relation, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.ListRelations(ctx, entityID)
}

type Direction string

const (
	DirectionIn  Direction = "in"
	DirectionOut Direction = "out"
)

func (Direction) Values() []string { return domain.Texts([]Direction{DirectionIn, DirectionOut}) }

type LinkedItem struct {
	Direction Direction            `json:"direction"`
	Label     string               `json:"label,omitempty"`
	Item      domain.EntitySummary `json:"item"`
}

type EntityLinks struct {
	Relations []LinkedItem           `json:"relations"`
	Backlinks []domain.EntitySummary `json:"backlinks"`
}

func (s *Service) EntityLinks(ctx context.Context, entityID uuid.UUID) (*EntityLinks, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	rels, err := view.ListRelations(ctx, entityID)
	if err != nil {
		return nil, err
	}
	rels = slices.DeleteFunc(rels, func(r domain.Relation) bool { return !isPlainLink(r) })
	otherEnd := func(r domain.Relation) (uuid.UUID, Direction) {
		if r.TargetID == entityID {
			return r.SourceID, DirectionIn
		}
		return r.TargetID, DirectionOut
	}
	var ends []uuid.UUID
	for _, r := range rels {
		id, _ := otherEnd(r)
		ends = append(ends, id)
	}
	known, err := view.SummariesOf(ctx, ends)
	if err != nil {
		return nil, err
	}
	linked := make([]LinkedItem, 0, len(rels))
	for _, r := range rels {
		id, dir := otherEnd(r)
		if other, ok := known[id]; ok {
			linked = append(linked, LinkedItem{Direction: dir, Label: r.Label, Item: other})
		}
	}
	backlinks, err := view.ListBacklinks(ctx, entityID)
	if err != nil {
		return nil, err
	}
	return &EntityLinks{Relations: linked, Backlinks: backlinks}, nil
}

type Connection struct {
	ID        uuid.UUID   `json:"id"`
	Type      domain.Type `json:"type"`
	Title     string      `json:"title"`
	Relation  string      `json:"relation"`
	Direction Direction   `json:"direction"`
	Label     string      `json:"label,omitempty"`
	Position  *float64    `json:"position,omitempty"`
}

func (s *Service) Connections(ctx context.Context, id uuid.UUID) ([]Connection, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	rels, err := view.ListRelations(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]Connection, 0, len(rels))
	ids := make([]uuid.UUID, 0, len(rels))
	for _, r := range rels {
		c := Connection{ID: r.TargetID, Relation: string(r.Type), Direction: DirectionOut, Label: r.Label, Position: r.Position}
		if r.TargetID == id {
			c.ID, c.Direction = r.SourceID, DirectionIn
		}
		out, ids = append(out, c), append(ids, c.ID)
	}
	known, err := view.SummariesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	out = slices.DeleteFunc(out, func(c Connection) bool { return known[c.ID].ID != c.ID })
	for i := range out {
		out[i].Type, out[i].Title = known[out[i].ID].Type, known[out[i].ID].Title
	}
	mentions, err := view.ListBacklinks(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, m := range mentions {
		out = append(out, Connection{ID: m.ID, Type: m.Type, Title: m.Title, Relation: "mentions", Direction: DirectionIn})
	}
	return out, nil
}
