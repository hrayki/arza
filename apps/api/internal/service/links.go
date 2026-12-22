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
	changes := map[string]any{"type": src.Type, "title": src.Title, "target": targetID, "target_title": dst.Title, "relation": relType, "label": label}
	if before, err := tx.GetRelation(ctx, sourceID, targetID, relType); err == nil {
		changes["before"] = map[string]any{"label": before.Label, "position": before.Position}
	} else if !errors.Is(err, domain.ErrNotFound) {
		return nil, err
	}
	if err := tx.UpsertRelation(ctx, sourceID, targetID, relType, label, nil); err != nil {
		return nil, err
	}
	return src, tx.Record(ctx, &sourceID, domain.ActionLinked, changes)
}

func (s *Service) UnlinkEntities(ctx context.Context, sourceID, targetID uuid.UUID, relType string) (bool, error) {
	var src *domain.Entity
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		relType, err := linkType(relType)
		if err != nil {
			return err
		}
		before, err := tx.GetRelation(ctx, sourceID, targetID, relType)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		if src, err = tx.GetEntity(ctx, sourceID, true); err != nil {
			return err
		}
		if err := tx.DeleteRelation(ctx, sourceID, targetID, relType); err != nil {
			return err
		}
		return tx.Record(ctx, &sourceID, domain.ActionUnlinked, map[string]any{
			"type": src.Type, "title": src.Title, "target": targetID, "relation": relType,
			"label": before.Label, "position": before.Position,
		})
	})
	if err != nil || src == nil {
		return false, err
	}
	s.publish(src.Type, sourceID, nil, domain.ActionUpdated)
	return true, nil
}

func undoLink(ctx context.Context, tx *store.Tx, source uuid.UUID, act *domain.Activity) error {
	targetStr, _ := act.Changes["target"].(string)
	target, err := uuid.Parse(targetStr)
	if err != nil {
		return domain.Invalid("id", "activity cannot be undone")
	}
	relType, _ := act.Changes["relation"].(string)
	restore := func(label any, position any) error {
		if _, err := tx.GetEntity(ctx, target, true); errors.Is(err, domain.ErrNotFound) {
			return domain.Invalid("id", "the linked item no longer exists")
		} else if err != nil {
			return err
		}
		l, _ := label.(string)
		var pos *float64
		if f, ok := position.(float64); ok {
			pos = &f
		}
		return tx.UpsertRelation(ctx, source, target, relType, l, pos)
	}
	if act.Action == domain.ActionUnlinked {
		return restore(act.Changes["label"], act.Changes["position"])
	}
	if before, ok := act.Changes["before"].(map[string]any); ok {
		return restore(before["label"], before["position"])
	}
	return tx.DeleteRelation(ctx, source, target, relType)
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
	linked := make([]LinkedItem, 0, len(rels))
	for _, r := range rels {
		if r.Type == domain.RelationInPlaylist || r.Type == domain.RelationInSeries {
			continue
		}
		otherID, dir := r.TargetID, "out"
		if r.TargetID == entityID {
			otherID, dir = r.SourceID, "in"
		}
		other, err := view.GetEntity(ctx, otherID, false)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
		}
		linked = append(linked, LinkedItem{RelationType: r.Type, Direction: dir, Label: r.Label, Item: summaryFromEntity(other)})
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
