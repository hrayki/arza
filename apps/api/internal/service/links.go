package service

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func linkType(relType string) (string, error) {
	switch relType {
	case "":
		return domain.RelationAttachedTo, nil
	case domain.RelationInSeries:
		return "", domain.Invalid("type", "change a series through its items")
	case domain.RelationInPlaylist:
		return "", domain.Invalid("type", "change a playlist through its tracks")
	}
	return relType, nil
}

func (s *Service) LinkEntities(ctx context.Context, sourceID, targetID uuid.UUID, relType, label string) error {
	var src *domain.Entity
	err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		src, err = linkEntities(ctx, tx, sourceID, targetID, relType, label)
		return err
	})
	if err != nil {
		return err
	}
	s.publish(src.Type, sourceID, nil, domain.ActionUpdated)
	return nil
}

func linkEntities(ctx context.Context, tx *store.Tx, sourceID, targetID uuid.UUID, relType, label string) (*domain.Entity, error) {
	relType, err := linkType(relType)
	if err != nil {
		return nil, err
	}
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
	return src, setLink(ctx, tx, src, dst, relType, label, nil)
}

func setLink(ctx context.Context, tx *store.Tx, src, dst *domain.Entity, relType, label string, position *float64) error {
	changes := map[string]any{"type": src.Type, "title": src.Title, "target": dst.ID, "target_title": dst.Title, "relation": relType, "label": label}
	if before, err := tx.GetRelation(ctx, src.ID, dst.ID, relType); err == nil {
		changes["before"] = map[string]any{"label": before.Label, "position": before.Position}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	if err := tx.UpsertRelation(ctx, src.ID, dst.ID, relType, label, position); err != nil {
		return err
	}
	return tx.Record(ctx, &src.ID, domain.ActionLinked, changes)
}

func removeLink(ctx context.Context, tx *store.Tx, src *domain.Entity, target uuid.UUID, relType string) error {
	before, err := tx.GetRelation(ctx, src.ID, target, relType)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if err := tx.DeleteRelation(ctx, src.ID, target, relType); err != nil {
		return err
	}
	return tx.Record(ctx, &src.ID, domain.ActionUnlinked, map[string]any{
		"type": src.Type, "title": src.Title, "target": target, "relation": relType,
		"label": before.Label, "position": before.Position,
	})
}

func (s *Service) UnlinkEntities(ctx context.Context, sourceID, targetID uuid.UUID, relType string) (bool, error) {
	var src *domain.Entity
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		relType, err := linkType(relType)
		if err != nil {
			return err
		}
		if _, err := tx.GetRelation(ctx, sourceID, targetID, relType); errors.Is(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if src, err = tx.GetEntity(ctx, sourceID, true); err != nil {
			return err
		}
		return removeLink(ctx, tx, src, targetID, relType)
	})
	if err != nil || src == nil {
		return false, err
	}
	s.publish(src.Type, sourceID, nil, domain.ActionUpdated)
	return true, nil
}

func undoLink(ctx context.Context, tx *store.Tx, src *domain.Entity, act *domain.Activity) error {
	targetStr, _ := act.Changes["target"].(string)
	target, err := uuid.Parse(targetStr)
	if err != nil {
		return errCannotUndo
	}
	relType, _ := act.Changes["relation"].(string)
	was, existed := act.Changes, act.Action == domain.ActionUnlinked
	if before, ok := act.Changes["before"].(map[string]any); ok {
		was, existed = before, true
	}
	if !existed {
		return removeLink(ctx, tx, src, target, relType)
	}
	dst, err := tx.GetEntity(ctx, target, true)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Invalid("id", "the linked item no longer exists")
	} else if err != nil {
		return err
	}
	var position *float64
	if p, ok := was["position"].(float64); ok {
		position = &p
	}
	return setLink(ctx, tx, src, dst, relType, metaString(was, "label"), position)
}

func (s *Service) ListRelations(ctx context.Context, entityID uuid.UUID) ([]domain.Relation, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.ListRelations(ctx, entityID)
}

type LinkedItem struct {
	RelationType string               `json:"relation_type"`
	Direction    string               `json:"direction"`
	Label        string               `json:"label,omitempty"`
	Item         domain.EntitySummary `json:"item"`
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
	rels = slices.DeleteFunc(rels, func(r domain.Relation) bool {
		return r.Type == domain.RelationInPlaylist || r.Type == domain.RelationInSeries
	})
	otherEnd := func(r domain.Relation) (uuid.UUID, string) {
		if r.TargetID == entityID {
			return r.SourceID, "in"
		}
		return r.TargetID, "out"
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
			linked = append(linked, LinkedItem{RelationType: r.Type, Direction: dir, Label: r.Label, Item: other})
		}
	}
	backlinks, err := view.ListBacklinks(ctx, entityID)
	if err != nil {
		return nil, err
	}
	return &EntityLinks{Relations: linked, Backlinks: backlinks}, nil
}

type Connection struct {
	ID        uuid.UUID `json:"id"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	Relation  string    `json:"relation"`
	Direction string    `json:"direction"`
	Label     string    `json:"label,omitempty"`
	Position  *float64  `json:"position,omitempty"`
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
		c := Connection{ID: r.TargetID, Relation: r.Type, Direction: "out", Label: r.Label, Position: r.Position}
		if r.TargetID == id {
			c.ID, c.Direction = r.SourceID, "in"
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
		out = append(out, Connection{ID: m.ID, Type: m.Type, Title: m.Title, Relation: "mentions", Direction: "in"})
	}
	return out, nil
}
