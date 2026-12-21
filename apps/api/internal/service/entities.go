package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type CreateEntityInput struct {
	Type       string         `json:"type"`
	Title      string         `json:"title"`
	Body       *string        `json:"body,omitempty"`
	Properties map[string]any `json:"properties,omitempty"`
	ParentID   *uuid.UUID     `json:"parent_id,omitempty"`
	Locked     bool           `json:"locked,omitempty"`
}

type UpdateEntityInput struct {
	Title           *string        `json:"title,omitempty"`
	Body            *string        `json:"body,omitempty"`
	Properties      map[string]any `json:"properties,omitempty"`
	MoveTo          *uuid.UUID     `json:"move_to,omitempty"`
	ClearParent     bool           `json:"clear_parent,omitempty"`
	Locked          *bool          `json:"locked,omitempty"`
	ExpectedVersion *int           `json:"expected_version,omitempty"`
}

func (s *Service) lockedForAI(ctx context.Context, p domain.Principal, id uuid.UUID) (bool, error) {
	if !p.IsAI() {
		return false, nil
	}
	return s.store.Q().IsLockedOrInLockedFolder(ctx, id)
}

func (s *Service) checkLockedForAI(ctx context.Context, p domain.Principal, id *uuid.UUID) error {
	if !p.IsAI() || id == nil {
		return nil
	}
	locked, err := s.store.Q().IsLockedOrInLockedFolder(ctx, *id)
	if err != nil {
		return err
	}
	if locked {
		return domain.ErrNotFound
	}
	return nil
}

func (s *Service) CreateEntity(ctx context.Context, in CreateEntityInput) (*domain.Entity, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	t, err := domain.LookupType(in.Type)
	if err != nil {
		return nil, err
	}
	if t.Managed {
		return nil, domain.Invalid("type", "%s items are managed automatically", t.Name)
	}
	if err := s.checkLockedForAI(ctx, p, in.ParentID); err != nil {
		return nil, err
	}
	if p.IsAI() && in.Locked {
		return nil, domain.ErrForbidden
	}
	props, err := t.ApplyProperties(map[string]any{}, in.Properties)
	if err != nil {
		return nil, err
	}
	var body *string
	if t.HasBody {
		b := ""
		if in.Body != nil {
			b = *in.Body
		}
		body = &b
	}
	e := &domain.Entity{
		ID:         domain.NewID(),
		Type:       t.Name,
		Title:      strings.TrimSpace(in.Title),
		Body:       body,
		Properties: props,
		ParentID:   in.ParentID,
		Metadata:   map[string]any{},
		Locked:     in.Locked,
	}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if in.ParentID != nil {
			parent, err := q.GetEntity(ctx, *in.ParentID, false)
			if err != nil {
				return domain.Invalid("parent_id", "parent not found")
			}
			if !t.AllowsParent(parent.Type) {
				return domain.Invalid("parent_id", "%s cannot be placed inside %s", t.Name, parent.Type)
			}
		}
		if err := q.InsertEntity(ctx, e); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &e.ID,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionCreated,
			Changes:    map[string]any{"type": e.Type, "title": e.Title},
		})
	})
	if err != nil {
		return nil, err
	}
	s.publish(e.Type, e.ID, e.ParentID, domain.ActionCreated)
	return s.store.Q().GetEntity(ctx, e.ID, false)
}

func (s *Service) GetEntity(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	return s.store.Q().GetEntity(ctx, id, false)
}

func (s *Service) UpdateEntity(ctx context.Context, id uuid.UUID, in UpdateEntityInput) (*domain.Entity, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	if in.MoveTo != nil {
		if err := s.checkLockedForAI(ctx, p, in.MoveTo); err != nil {
			return nil, err
		}
	}
	if p.IsAI() && in.Locked != nil {
		return nil, domain.ErrForbidden
	}

	var updated *domain.Entity
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		cur, err := q.GetEntity(ctx, id, false)
		if err != nil {
			return err
		}
		t, err := domain.LookupType(cur.Type)
		if err != nil {
			return err
		}
		if cur.Type == "file_folder" && cur.Metadata["builtin"] != nil && (in.Title != nil || in.MoveTo != nil || in.ClearParent) {
			return domain.Invalid("id", "built-in folders cannot be renamed or moved")
		}
		before := snapshotEntity(cur)

		if in.Title != nil {
			cur.Title = strings.TrimSpace(*in.Title)
		}
		if in.Body != nil && t.HasBody {
			b := *in.Body
			cur.Body = &b
		}
		if len(in.Properties) > 0 {
			props, err := t.ApplyProperties(cur.Properties, in.Properties)
			if err != nil {
				return err
			}
			cur.Properties = props
		}
		if in.ClearParent {
			cur.ParentID = nil
		} else if in.MoveTo != nil {
			if *in.MoveTo == cur.ID {
				return domain.Invalid("move_to", "cannot move an item into itself")
			}
			parent, err := q.GetEntity(ctx, *in.MoveTo, false)
			if err != nil {
				return domain.Invalid("move_to", "target folder not found")
			}
			if !t.AllowsParent(parent.Type) {
				return domain.Invalid("move_to", "%s cannot be moved into %s", t.Name, parent.Type)
			}
			if inside, err := q.IsAncestor(ctx, cur.ID, parent.ID); err != nil {
				return err
			} else if inside {
				return domain.Invalid("move_to", "cannot move a folder into one of its own folders")
			}
			cur.ParentID = in.MoveTo
		}
		if in.Locked != nil {
			cur.Locked = *in.Locked
		}
		if err := q.UpdateEntity(ctx, cur, in.ExpectedVersion); err != nil {
			return err
		}
		updated = cur
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &cur.ID,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionUpdated,
			Changes:    map[string]any{"type": cur.Type, "title": cur.Title, "before": before},
		})
	})
	if err != nil {
		return nil, err
	}
	s.publish(updated.Type, updated.ID, updated.ParentID, domain.ActionUpdated)
	return s.store.Q().GetEntity(ctx, id, false)
}

func (s *Service) DeleteEntity(ctx context.Context, id uuid.UUID) error {
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return err
	}
	var typ string
	var parentID *uuid.UUID
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		cur, err := q.GetEntity(ctx, id, false)
		if err != nil {
			return err
		}
		if cur.Type == "file_folder" && cur.Metadata["builtin"] != nil {
			return domain.Invalid("id", "built-in folders cannot be deleted")
		}
		typ, parentID = cur.Type, cur.ParentID
		cascaded, err := trashWith(ctx, q, id)
		if err != nil {
			return err
		}
		changes := map[string]any{"type": cur.Type, "title": cur.Title}
		if len(cascaded) > 0 {
			changes["cascade"] = cascaded
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &id,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionDeleted,
			Changes:    changes,
		})
	})
	if err != nil {
		return err
	}
	s.publish(typ, id, parentID, domain.ActionDeleted)
	return nil
}

func trashWith(ctx context.Context, q *store.Queries, id uuid.UUID) ([]uuid.UUID, error) {
	inside, err := q.LiveDescendants(ctx, id)
	if err != nil {
		return nil, err
	}
	files, err := q.IDsOfType(ctx, append([]uuid.UUID{id}, inside...), "file")
	if err != nil {
		return nil, err
	}
	seen := map[uuid.UUID]bool{id: true}
	var cascaded []uuid.UUID
	for _, c := range inside {
		if !seen[c] {
			seen[c] = true
			cascaded = append(cascaded, c)
		}
	}
	for _, f := range files {
		tracks, err := q.TracksOfFile(ctx, f, false)
		if err != nil {
			return nil, err
		}
		for _, t := range tracks {
			if !seen[t] {
				seen[t] = true
				cascaded = append(cascaded, t)
			}
		}
	}
	if err := q.SoftDeleteEntity(ctx, id); err != nil {
		return nil, err
	}
	for _, c := range cascaded {
		if err := q.SoftDeleteEntity(ctx, c); err != nil && !errors.Is(err, domain.ErrNotFound) {
			return nil, err
		}
	}
	return cascaded, nil
}

func cascadeIDs(changes map[string]any) []uuid.UUID {
	raw, _ := changes["cascade"].([]any)
	out := make([]uuid.UUID, 0, len(raw))
	for _, v := range raw {
		if str, ok := v.(string); ok {
			if id, err := uuid.Parse(str); err == nil {
				out = append(out, id)
			}
		}
	}
	return out
}

func (s *Service) ListEntities(ctx context.Context, f store.ListFilter) ([]domain.EntitySummary, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if p.IsAI() {
		f.ExcludeLocked = true
	}
	return s.store.Q().ListEntities(ctx, f)
}

func (s *Service) Search(ctx context.Context, query string, types []string, limit int) ([]domain.EntitySummary, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	return s.store.Q().SearchEntities(ctx, query, types, p.IsAI(), limit)
}

func (s *Service) LinkEntities(ctx context.Context, sourceID, targetID uuid.UUID, relType, label string) error {
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if err := s.checkLockedForAI(ctx, p, &sourceID); err != nil {
		return err
	}
	if err := s.checkLockedForAI(ctx, p, &targetID); err != nil {
		return err
	}
	if relType == "" {
		relType = domain.RelationAttachedTo
	}
	if sourceID == targetID {
		return domain.Invalid("target_id", "an item can't be linked to itself")
	}
	var src *domain.Entity
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		if src, err = q.GetEntity(ctx, sourceID, false); errors.Is(err, domain.ErrNotFound) {
			return domain.Invalid("source_id", "no item with id %s", sourceID)
		} else if err != nil {
			return err
		}
		dst, err := q.GetEntity(ctx, targetID, false)
		if errors.Is(err, domain.ErrNotFound) {
			return domain.Invalid("target_id", "no item with id %s", targetID)
		} else if err != nil {
			return err
		}
		changes := map[string]any{"type": src.Type, "title": src.Title, "target": targetID, "target_title": dst.Title, "relation": relType, "label": label}
		if before, err := q.GetRelation(ctx, sourceID, targetID, relType); err == nil {
			changes["before"] = map[string]any{"label": before.Label, "position": before.Position}
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err := q.UpsertRelation(ctx, sourceID, targetID, relType, label, nil); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID: &sourceID, ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action: domain.ActionLinked, Changes: changes,
		})
	})
	if err != nil {
		return err
	}
	s.publish(src.Type, sourceID, nil, domain.ActionUpdated)
	return nil
}

func (s *Service) UnlinkEntities(ctx context.Context, sourceID, targetID uuid.UUID, relType string) error {
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if err := s.checkLockedForAI(ctx, p, &sourceID); err != nil {
		return err
	}
	if relType == "" {
		relType = domain.RelationAttachedTo
	}
	var typ string
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		before, err := q.GetRelation(ctx, sourceID, targetID, relType)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		src, err := q.GetEntity(ctx, sourceID, true)
		if err != nil {
			return err
		}
		typ = src.Type
		if err := q.DeleteRelation(ctx, sourceID, targetID, relType); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID: &sourceID, ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action: domain.ActionUnlinked,
			Changes: map[string]any{"type": src.Type, "title": src.Title, "target": targetID, "relation": relType,
				"label": before.Label, "position": before.Position},
		})
	})
	if err != nil || typ == "" {
		return err
	}
	s.publish(typ, sourceID, nil, domain.ActionUpdated)
	return nil
}

func (s *Service) ListRelations(ctx context.Context, entityID uuid.UUID) ([]domain.Relation, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &entityID); err != nil {
		return nil, err
	}
	rels, err := s.store.Q().ListRelations(ctx, entityID)
	if err != nil || !p.IsAI() {
		return rels, err
	}
	out := make([]domain.Relation, 0, len(rels))
	for _, r := range rels {
		other := r.TargetID
		if other == entityID {
			other = r.SourceID
		}
		if hidden, err := s.hiddenFromAI(ctx, p, other); err != nil {
			return nil, err
		} else if !hidden {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *Service) hiddenFromAI(ctx context.Context, p domain.Principal, id uuid.UUID) (bool, error) {
	if !p.IsAI() {
		return false, nil
	}
	if gone, err := s.store.Q().IsDeleted(ctx, id); err != nil || gone {
		return gone, err
	}
	return s.store.Q().IsLockedOrInLockedFolder(ctx, id)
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
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &entityID); err != nil {
		return nil, err
	}
	rels, err := s.store.Q().ListRelations(ctx, entityID)
	if err != nil {
		return nil, err
	}
	linked := make([]LinkedItem, 0, len(rels))
	for _, r := range rels {
		if r.Type == domain.RelationInPlaylist || r.Type == domain.RelationInSeries {
			continue
		}
		otherID := r.TargetID
		dir := "out"
		if r.TargetID == entityID {
			otherID = r.SourceID
			dir = "in"
		}
		if hidden, err := s.lockedForAI(ctx, p, otherID); err != nil || hidden {
			continue
		}
		other, err := s.store.Q().GetEntity(ctx, otherID, false)
		if err != nil {
			continue
		}
		builtin, _ := other.Metadata["builtin"].(string)
		linked = append(linked, LinkedItem{
			RelationType: r.Type,
			Direction:    dir,
			Label:        r.Label,
			Item: domain.EntitySummary{
				ID: other.ID, Type: other.Type, Title: other.Title, ParentID: other.ParentID,
				Properties: other.Properties, Metadata: other.Metadata, Locked: other.Locked,
				Builtin: builtin, UpdatedAt: other.UpdatedAt,
			},
		})
	}
	backlinks, err := s.store.Q().ListBacklinks(ctx, entityID, p.IsAI())
	if err != nil {
		return nil, err
	}
	return &EntityLinks{Relations: linked, Backlinks: backlinks}, nil
}

func (s *Service) EditEntityBody(ctx context.Context, id uuid.UUID, oldText, newText string, replaceAll bool, mode string) (*domain.Entity, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	cur, err := s.store.Q().GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	t, err := domain.LookupType(cur.Type)
	if err != nil {
		return nil, err
	}
	if !t.HasBody {
		return nil, domain.Invalid("id", "%s items do not have a body", cur.Type)
	}
	body := ""
	if cur.Body != nil {
		body = *cur.Body
	}
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "overwrite" {
		return nil, domain.Invalid("mode", "mode must be replace, append, or prepend")
	}
	next, err := applyTextEdit(body, oldText, newText, replaceAll, m, "body")
	if err != nil {
		return nil, err
	}
	return s.UpdateEntity(ctx, id, UpdateEntityInput{Body: &next})
}

func (s *Service) ListTrash(ctx context.Context, types []string, limit, offset int) ([]domain.EntitySummary, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	return s.store.Q().ListTrash(ctx, types, p.IsAI(), limit, offset)
}

func (s *Service) RestoreEntity(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &id); err != nil {
		return nil, err
	}
	var typ string
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		cur, err := q.GetEntity(ctx, id, true)
		if err != nil {
			return err
		}
		typ = cur.Type
		if err := q.RestoreEntity(ctx, id); err != nil {
			return err
		}
		if acts, err := q.ListActivity(ctx, &id, domain.ActionDeleted, 1, 0); err != nil {
			return err
		} else if len(acts) == 1 && acts[0].UndoneAt == nil {
			for _, c := range cascadeIDs(acts[0].Changes) {
				if err := q.RestoreEntity(ctx, c); err != nil && !errors.Is(err, domain.ErrNotFound) {
					return err
				}
			}
		}
		if cur.ParentID != nil {
			if gone, err := q.IsDeleted(ctx, *cur.ParentID); err != nil {
				return err
			} else if gone {
				if err := q.SetParent(ctx, id, nil); err != nil {
					return err
				}
			}
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID:   &id,
			ActorKind:  p.Actor.Kind,
			ActorID:    p.Actor.ID,
			ActorLabel: p.Actor.Label,
			Action:     domain.ActionUpdated,
			Changes:    map[string]any{"type": cur.Type, "title": cur.Title, "restored": true},
		})
	})
	if err != nil {
		return nil, err
	}
	s.publish(typ, id, nil, domain.ActionUpdated)
	return s.store.Q().GetEntity(ctx, id, false)
}

func (s *Service) PinnedNotes(ctx context.Context) ([]domain.Entity, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	return s.store.Q().PinnedNotes(ctx, p.IsAI())
}

func (s *Service) ListActivity(ctx context.Context, entityID *uuid.UUID, action string, limit, offset int) ([]domain.Activity, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if action != "" && action != domain.ActionCreated && action != domain.ActionUpdated && action != domain.ActionDeleted {
		return nil, domain.Invalid("action", "unknown action %q", action)
	}
	if !p.IsAI() {
		return s.store.Q().ListActivity(ctx, entityID, action, limit, offset)
	}
	if entityID != nil {
		if err := s.checkLockedForAI(ctx, p, entityID); err != nil {
			return nil, err
		}
	}
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	out := []domain.Activity{}
	hidden := map[uuid.UUID]bool{}
	skipped := 0
	for page := offset; len(out) < limit; {
		batch, err := s.store.Q().ListActivity(ctx, entityID, action, limit, page)
		if err != nil {
			return nil, err
		}
		for _, a := range batch {
			h, err := s.activityHiddenFromAI(ctx, a, hidden)
			if err != nil {
				return nil, err
			}
			if h {
				skipped++
				continue
			}
			if len(out) < limit {
				if err := s.redactForAI(ctx, &a, hidden); err != nil {
					return nil, err
				}
				out = append(out, a)
			}
		}
		if len(batch) < limit || skipped > 10*limit {
			break
		}
		page += len(batch)
	}
	return out, nil
}

func (s *Service) activityHiddenFromAI(ctx context.Context, a domain.Activity, cache map[uuid.UUID]bool) (bool, error) {
	if snapshotLocked(a.Changes["before"]) || snapshotLocked(a.Changes["after"]) {
		return true, nil
	}
	if target, ok := a.Changes["target"].(string); ok {
		if id, err := uuid.Parse(target); err == nil {
			if h, err := s.lockedCached(ctx, id, cache); err != nil || h {
				return h, err
			}
		}
	}
	if a.EntityID == nil {
		return false, nil
	}
	return s.lockedCached(ctx, *a.EntityID, cache)
}

func (s *Service) lockedCached(ctx context.Context, id uuid.UUID, cache map[uuid.UUID]bool) (bool, error) {
	if h, ok := cache[id]; ok {
		return h, nil
	}
	h, err := s.store.Q().IsLockedOrInLockedFolder(ctx, id)
	if err != nil {
		return false, err
	}
	cache[id] = h
	return h, nil
}

func (s *Service) redactForAI(ctx context.Context, a *domain.Activity, cache map[uuid.UUID]bool) error {
	for _, key := range []string{"series_before", "tracks_before", "cascade"} {
		raw, ok := a.Changes[key].([]any)
		if !ok {
			continue
		}
		kept := make([]any, 0, len(raw))
		for _, v := range raw {
			idStr, _ := v.(string)
			if m, ok := v.(map[string]any); ok {
				idStr, _ = m["id"].(string)
			}
			id, err := uuid.Parse(idStr)
			if err != nil {
				continue
			}
			if h, err := s.lockedCached(ctx, id, cache); err != nil {
				return err
			} else if !h {
				kept = append(kept, v)
			}
		}
		changes := make(map[string]any, len(a.Changes))
		for k, v := range a.Changes {
			changes[k] = v
		}
		changes[key] = kept
		a.Changes = changes
	}
	return nil
}

func snapshotLocked(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	locked, _ := m["locked"].(bool)
	return locked
}

func (s *Service) UndoActivity(ctx context.Context, activityID uuid.UUID) error {
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if act, err := s.store.Q().GetActivity(ctx, activityID); err == nil && act.Changes["content_before"] != nil {
		s.indexMu.Lock()
		defer s.indexMu.Unlock()
	}
	var typ string
	var eid uuid.UUID
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		act, err := q.GetActivity(ctx, activityID)
		if err != nil {
			return err
		}
		if act.UndoneAt != nil {
			return domain.Invalid("id", "activity cannot be undone")
		}
		if key, ok := act.Changes["setting"].(string); ok && act.EntityID == nil {
			if !allowedSettings[key] {
				return domain.Invalid("id", "activity cannot be undone")
			}
			if p.IsAI() && ownerOnlySettings[key] {
				return domain.ErrForbidden
			}
			typ = "settings"
			if err := q.SetSetting(ctx, key, act.Changes["before"]); err != nil {
				return err
			}
			return q.MarkActivityUndone(ctx, activityID)
		}
		if act.EntityID == nil {
			return domain.Invalid("id", "activity cannot be undone")
		}
		eid = *act.EntityID
		if p.IsAI() {
			if snapshotLocked(act.Changes["before"]) || snapshotLocked(act.Changes["after"]) {
				return domain.ErrForbidden
			}
			if locked, err := q.IsLockedOrInLockedFolder(ctx, eid); err != nil {
				return err
			} else if locked {
				return domain.ErrForbidden
			}
			if target, err := uuid.Parse(fmt.Sprint(act.Changes["target"])); err == nil {
				if locked, err := q.IsLockedOrInLockedFolder(ctx, target); err != nil {
					return err
				} else if locked {
					return domain.ErrForbidden
				}
			}
		}
		switch act.Action {
		case domain.ActionLinked, domain.ActionUnlinked:
			cur, err := q.GetEntity(ctx, eid, true)
			if err != nil {
				return err
			}
			typ = cur.Type
			if err := undoLink(ctx, q, eid, act); err != nil {
				return err
			}
		case domain.ActionCreated:
			if cur, err := q.GetEntity(ctx, eid, false); err == nil {
				typ = cur.Type
				if _, err := trashWith(ctx, q, eid); err != nil {
					return err
				}
			}
		case domain.ActionDeleted:
			if err := q.RestoreEntity(ctx, eid); err != nil {
				return err
			}
			for _, c := range cascadeIDs(act.Changes) {
				if err := q.RestoreEntity(ctx, c); err != nil && !errors.Is(err, domain.ErrNotFound) {
					return err
				}
			}
			cur, err := q.GetEntity(ctx, eid, false)
			if err != nil {
				return err
			}
			typ = cur.Type
			if cur.ParentID != nil {
				if gone, err := q.IsDeleted(ctx, *cur.ParentID); err != nil {
					return err
				} else if gone {
					if err := q.SetParent(ctx, eid, nil); err != nil {
						return err
					}
				}
			}
		case domain.ActionUpdated:
			if raw, ok := act.Changes["tracks_before"].([]any); ok {
				typ = "playlist"
				var ids []uuid.UUID
				for _, v := range raw {
					str, _ := v.(string)
					if id, err := uuid.Parse(str); err == nil {
						if _, err := q.GetEntity(ctx, id, true); err == nil {
							ids = append(ids, id)
						}
					}
				}
				if err := q.ReplaceRelations(ctx, eid, domain.RelationInPlaylist, ids); err != nil {
					return err
				}
				break
			}
			if before, ok := act.Changes["content_before"].(map[string]any); ok {
				typ = "file"
				if err := s.undoFileContent(ctx, q, eid, before); err != nil {
					return err
				}
				break
			}
			if raw, ok := act.Changes["series_before"].([]any); ok {
				typ = "series"
				entries := make([]store.LabeledTarget, 0, len(raw))
				for i, v := range raw {
					m, _ := v.(map[string]any)
					idStr, _ := m["id"].(string)
					id, err := uuid.Parse(idStr)
					if err != nil {
						continue
					}
					if _, err := q.GetEntity(ctx, id, true); err != nil {
						continue
					}
					pos := float64(i + 1)
					if p, ok := m["position"].(float64); ok {
						pos = p
					}
					lbl, _ := m["label"].(string)
					entries = append(entries, store.LabeledTarget{TargetID: id, Position: pos, Label: lbl})
				}
				if err := q.ReplaceLabeledRelations(ctx, eid, domain.RelationInSeries, entries); err != nil {
					return err
				}
				break
			}
			beforeRaw, ok := act.Changes["before"]
			if !ok {
				return domain.Invalid("id", "no prior snapshot to restore")
			}
			b, _ := json.Marshal(beforeRaw)
			var snap entitySnapshot
			if err := json.Unmarshal(b, &snap); err != nil {
				return err
			}
			cur, err := q.GetEntity(ctx, eid, true)
			if err != nil {
				return err
			}
			t, err := domain.LookupType(cur.Type)
			if err != nil {
				return err
			}
			typ = cur.Type
			if snap.ParentID != nil {
				if _, err := q.GetEntity(ctx, *snap.ParentID, true); errors.Is(err, domain.ErrNotFound) {
					snap.ParentID = nil
				} else if err != nil {
					return err
				}
			}
			if snap.ParentID != nil {
				if *snap.ParentID == cur.ID {
					return domain.Invalid("id", "undoing this would put a folder inside itself")
				}
				if inside, err := q.IsAncestor(ctx, cur.ID, *snap.ParentID); err != nil {
					return err
				} else if inside {
					return domain.Invalid("id", "undoing this would put a folder inside one of its own folders")
				}
			}
			cur.Title = snap.Title
			cur.Body = snap.Body
			cur.Properties = t.KnownProperties(snap.Properties)
			cur.ParentID = snap.ParentID
			cur.Locked = snap.Locked
			if err := q.UpdateEntity(ctx, cur, nil); err != nil {
				return err
			}
		}
		return q.MarkActivityUndone(ctx, activityID)
	})
	if err != nil {
		return err
	}
	if typ == "file" {
		s.nudgeFiles()
	}
	s.publish(typ, eid, nil, "undone")
	return nil
}

func applyTextEdit(body, oldText, newText string, replaceAll bool, mode, where string) (string, error) {
	switch mode {
	case "append":
		if body == "" || strings.HasSuffix(body, "\n") {
			return body + newText, nil
		}
		return body + "\n" + newText, nil
	case "prepend":
		if body == "" || strings.HasSuffix(newText, "\n") {
			return newText + body, nil
		}
		return newText + "\n" + body, nil
	case "overwrite":
		return newText, nil
	case "", "replace":
		if oldText == "" {
			return "", domain.Invalid("old_text", "old_text is required for replace mode (or use mode append/prepend)")
		}
		count := strings.Count(body, oldText)
		if count == 0 {
			return "", domain.Invalid("old_text", "text not found in %s", where)
		}
		if count > 1 && !replaceAll {
			return "", domain.Invalid("old_text", "text appears %d times in %s; provide more context or set replace_all=true", count, where)
		}
		if replaceAll {
			return strings.ReplaceAll(body, oldText, newText), nil
		}
		return strings.Replace(body, oldText, newText, 1), nil
	}
	return "", domain.Invalid("mode", "mode must be replace, append, or prepend")
}

func undoLink(ctx context.Context, q *store.Queries, source uuid.UUID, act *domain.Activity) error {
	targetStr, _ := act.Changes["target"].(string)
	target, err := uuid.Parse(targetStr)
	if err != nil {
		return domain.Invalid("id", "activity cannot be undone")
	}
	relType, _ := act.Changes["relation"].(string)
	restore := func(label any, position any) error {
		if _, err := q.GetEntity(ctx, target, true); err != nil {
			return domain.Invalid("id", "the linked item no longer exists")
		}
		l, _ := label.(string)
		var pos *float64
		if f, ok := position.(float64); ok {
			pos = &f
		}
		return q.UpsertRelation(ctx, source, target, relType, l, pos)
	}
	if act.Action == domain.ActionUnlinked {
		return restore(act.Changes["label"], act.Changes["position"])
	}
	if before, ok := act.Changes["before"].(map[string]any); ok {
		return restore(before["label"], before["position"])
	}
	return q.DeleteRelation(ctx, source, target, relType)
}

type entitySnapshot struct {
	Title      string         `json:"title"`
	Body       *string        `json:"body,omitempty"`
	Properties map[string]any `json:"properties"`
	ParentID   *uuid.UUID     `json:"parent_id,omitempty"`
	Locked     bool           `json:"locked"`
}

func snapshotEntity(e *domain.Entity) entitySnapshot {
	return entitySnapshot{
		Title:      e.Title,
		Body:       e.Body,
		Properties: e.Properties,
		ParentID:   e.ParentID,
		Locked:     e.Locked,
	}
}
