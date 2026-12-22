package service

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Service) ListActivity(ctx context.Context, entityID *uuid.UUID, action string, limit, offset int) ([]domain.Activity, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if action != "" && action != domain.ActionCreated && action != domain.ActionUpdated && action != domain.ActionDeleted {
		return nil, domain.Invalid("action", "unknown action %q", action)
	}
	return view.ListActivity(ctx, entityID, action, limit, offset)
}

var (
	errVersionGone = domain.Invalid("id", "that version of the file is no longer kept")
	errCannotUndo  = domain.Invalid("id", "activity cannot be undone")
)

func (s *Service) UndoActivity(ctx context.Context, activityID uuid.UUID) error {
	if _, err := access.Writer(ctx); err != nil {
		return err
	}
	view, err := s.library.View(ctx)
	if err != nil {
		return err
	}
	act, err := view.GetActivity(ctx, activityID)
	if err != nil {
		return err
	}
	if act.UndoneAt != nil {
		return errAlreadyUndone
	}
	if degrees := intMeta(act.Changes["rotated"]); degrees != 0 && act.EntityID != nil {
		_, err := s.rotate(ctx, *act.EntityID, -degrees, func(tx *store.Tx) error {
			_, err := claimUndo(ctx, tx, activityID)
			return err
		})
		return err
	}
	if before, ok := act.Changes["content_before"].(map[string]any); ok {
		if kept, err := s.storage.Files().Has(ctx, metaString(before, "key")); err != nil {
			return err
		} else if !kept {
			return errVersionGone
		}
	}
	typ, id := "settings", uuid.Nil
	err = s.library.Change(ctx, func(tx *store.Tx) error {
		act, err := claimUndo(ctx, tx, activityID)
		if err != nil {
			return err
		}
		if act.EntityID == nil {
			return undoSetting(ctx, tx, act)
		}
		id = *act.EntityID
		typ, err = undoEntity(ctx, tx, id, act)
		return err
	})
	if err != nil {
		return err
	}
	if typ == "file" {
		s.nudgeFiles()
	}
	s.publish(typ, id, nil, "undone")
	return nil
}

var errAlreadyUndone = domain.Invalid("id", "this change is already undone")

func claimUndo(ctx context.Context, tx *store.Tx, id uuid.UUID) (*domain.Activity, error) {
	act, err := tx.GetActivity(ctx, id)
	if err != nil {
		return nil, err
	}
	if act.UndoneAt != nil {
		return nil, errAlreadyUndone
	}
	return act, tx.MarkActivityUndone(ctx, id)
}

func undoSetting(ctx context.Context, tx *store.Tx, act *domain.Activity) error {
	key, _ := act.Changes["setting"].(string)
	if !allowedSettings[key] {
		return errCannotUndo
	}
	return changeSetting(ctx, tx, key, act.Changes["before"])
}

func undoEntity(ctx context.Context, tx *store.Tx, id uuid.UUID, act *domain.Activity) (string, error) {
	cur, err := tx.GetEntity(ctx, id, true)
	if err != nil {
		return "", err
	}
	switch act.Action {
	case domain.ActionLinked, domain.ActionUnlinked:
		return cur.Type, undoLink(ctx, tx, cur, act)
	case domain.ActionCreated:
		if live, err := tx.IsLive(ctx, id); err != nil || !live {
			return cur.Type, err
		}
		return cur.Type, trash(ctx, tx, cur)
	case domain.ActionDeleted:
		_, err := restore(ctx, tx, id, &act.ID)
		return cur.Type, err
	case domain.ActionUpdated:
		if restored, _ := act.Changes["restored"].(bool); restored {
			return cur.Type, trash(ctx, tx, cur)
		}
		if raw, ok := act.Changes["tracks_before"].([]any); ok {
			return cur.Type, undoMembers(ctx, tx, cur, tracksOf, slotsBefore(raw))
		}
		if raw, ok := act.Changes["series_before"].([]any); ok {
			return cur.Type, undoMembers(ctx, tx, cur, titlesOf, slotsBefore(raw))
		}
		if before, ok := act.Changes["content_before"].(map[string]any); ok {
			return cur.Type, undoFileContent(ctx, tx, cur, before)
		}
		return cur.Type, undoEdit(ctx, tx, cur, act)
	}
	return cur.Type, errCannotUndo
}

func slotsBefore(raw []any) []slot {
	out := make([]slot, 0, len(raw))
	for i, v := range raw {
		sl := slot{pos: float64(i + 1)}
		idStr, _ := v.(string)
		if m, ok := v.(map[string]any); ok {
			idStr, _ = m["id"].(string)
			sl.label, _ = m["label"].(string)
			if p, ok := m["position"].(float64); ok {
				sl.pos = p
			}
		}
		id, err := uuid.Parse(idStr)
		if err != nil {
			continue
		}
		sl.id = id
		out = append(out, sl)
	}
	return out
}

func undoEdit(ctx context.Context, tx *store.Tx, cur *domain.Entity, act *domain.Activity) error {
	t, err := domain.LookupType(cur.Type)
	if err != nil {
		return err
	}
	snap, err := withoutEdit(ctx, tx, cur, act)
	if err != nil {
		return err
	}
	if snap.ParentID != nil {
		live, err := tx.IsLive(ctx, *snap.ParentID)
		if err != nil {
			return err
		}
		if !live {
			if locked, err := tx.AnyLocked(ctx, snap.ParentID, cur.ParentID); err != nil {
				return err
			} else if locked {
				snap.Locked = true
			}
			snap.ParentID = nil
		}
	}
	if snap.ParentID != nil {
		if *snap.ParentID == cur.ID {
			return domain.Invalid("id", "undoing this would put a folder inside itself")
		}
		if inside, err := tx.IsAncestor(ctx, cur.ID, *snap.ParentID); err != nil {
			return err
		} else if inside {
			return domain.Invalid("id", "undoing this would put a folder inside one of its own folders")
		}
	}
	was := snapshotEntity(cur)
	cur.Title = snap.Title
	cur.Body = snap.Body
	cur.Properties, _ = t.Accept(snap.Properties)
	cur.KeepWithheld(t.KnownProperties(act.Withheld()))
	cur.ParentID = snap.ParentID
	cur.Locked = snap.Locked
	if err := tx.UpdateEntity(ctx, cur, nil); err != nil {
		return err
	}
	changes := map[string]any{"type": cur.Type, "title": cur.Title, "before": was}
	if fields, ok := act.Changes[metadataBefore].(map[string]any); ok {
		if changes[metadataBefore], err = patchMetadata(ctx, tx, cur.ID, fields); err != nil {
			return err
		}
	}
	return tx.Record(ctx, &cur.ID, domain.ActionUpdated, changes)
}

func withoutEdit(ctx context.Context, tx *store.Tx, cur *domain.Entity, act *domain.Activity) (entitySnapshot, error) {
	now := snapshotEntity(cur)
	now.Properties = cur.Properties
	before, ok := snapshotIn(act)
	if !ok {
		return now, domain.Invalid("id", "no prior snapshot to restore")
	}
	after := now
	next, err := tx.NextEdit(ctx, act)
	if err != nil {
		return now, err
	}
	if next != nil {
		if after, ok = snapshotIn(next); !ok {
			after = now
		}
	}
	if before.Title != after.Title {
		now.Title = before.Title
	}
	if !same(before.Body, after.Body) {
		now.Body = before.Body
	}
	if !same(before.ParentID, after.ParentID) {
		now.ParentID = before.ParentID
	}
	if before.Locked != after.Locked {
		now.Locked = before.Locked
	}
	now.Properties = maps.Clone(now.Properties)
	for key, was := range before.Properties {
		if became, kept := after.Properties[key]; !kept || !reflect.DeepEqual(was, became) {
			now.Properties[key] = was
		}
	}
	for key := range after.Properties {
		if _, had := before.Properties[key]; !had {
			delete(now.Properties, key)
		}
	}
	return now, nil
}

func snapshotIn(act *domain.Activity) (snap entitySnapshot, ok bool) {
	b, err := json.Marshal(act.Changes["before"])
	return snap, err == nil && act.Changes["before"] != nil && json.Unmarshal(b, &snap) == nil
}

func same[T comparable](a, b *T) bool { return a == b || (a != nil && b != nil && *a == *b) }

const metadataBefore = "metadata_before"

func patchMetadata(ctx context.Context, tx *store.Tx, id uuid.UUID, fields map[string]any) (was map[string]any, err error) {
	was = map[string]any{}
	return was, tx.ChangeMetadata(ctx, id, func(md map[string]any) error {
		for key, value := range fields {
			was[key] = md[key]
			if value == nil {
				delete(md, key)
			} else {
				md[key] = value
			}
		}
		return nil
	})
}
