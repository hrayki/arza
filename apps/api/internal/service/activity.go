package service

import (
	"context"
	"encoding/json"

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

var errVersionGone = domain.Invalid("id", "that version of the file is no longer kept")

func (s *Service) UndoActivity(ctx context.Context, activityID uuid.UUID) error {
	if _, err := access.Writer(ctx); err != nil {
		return err
	}
	view, err := s.library.View(ctx)
	if err != nil {
		return err
	}
	if act, err := view.GetActivity(ctx, activityID); err != nil {
		return err
	} else if before, ok := act.Changes["content_before"].(map[string]any); ok {
		s.indexMu.Lock()
		defer s.indexMu.Unlock()
		key, _ := before["key"].(string)
		if kept, err := s.storage.Files().Has(ctx, key); err != nil || !kept {
			return errVersionGone
		}
	}
	var typ string
	var eid uuid.UUID
	err = s.library.Change(ctx, func(tx *store.Tx) error {
		act, err := tx.GetActivity(ctx, activityID)
		if err != nil {
			return err
		}
		if act.UndoneAt != nil {
			return domain.Invalid("id", "this change is already undone")
		}
		if act.EntityID == nil {
			typ, err = "settings", undoSetting(ctx, tx, act)
		} else {
			eid = *act.EntityID
			typ, err = s.undoEntity(ctx, tx, eid, act)
		}
		if err != nil {
			return err
		}
		return tx.MarkActivityUndone(ctx, activityID)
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

func undoSetting(ctx context.Context, tx *store.Tx, act *domain.Activity) error {
	key, _ := act.Changes["setting"].(string)
	if !allowedSettings[key] {
		return domain.Invalid("id", "activity cannot be undone")
	}
	if ownerOnlySettings[key] && !tx.Who().IsOwner() {
		return domain.ErrForbidden
	}
	return tx.SetSetting(ctx, key, act.Changes["before"])
}

func (s *Service) undoEntity(ctx context.Context, tx *store.Tx, id uuid.UUID, act *domain.Activity) (string, error) {
	cur, err := tx.GetEntity(ctx, id, true)
	if err != nil {
		return "", err
	}
	switch act.Action {
	case domain.ActionLinked, domain.ActionUnlinked:
		return cur.Type, undoLink(ctx, tx, id, act)
	case domain.ActionCreated:
		if live, err := tx.IsLive(ctx, id); err != nil || !live {
			return cur.Type, err
		}
		_, err := tx.Trash(ctx, id)
		return cur.Type, err
	case domain.ActionDeleted:
		return cur.Type, tx.Restore(ctx, id, &act.ID)
	case domain.ActionUpdated:
		if raw, ok := act.Changes["tracks_before"].([]any); ok {
			return cur.Type, undoMembers(ctx, tx, id, domain.RelationInPlaylist, slotsBefore(raw), false)
		}
		if raw, ok := act.Changes["series_before"].([]any); ok {
			return cur.Type, undoMembers(ctx, tx, id, domain.RelationInSeries, slotsBefore(raw), true)
		}
		if before, ok := act.Changes["content_before"].(map[string]any); ok {
			return cur.Type, undoFileContent(ctx, tx, id, before)
		}
		return cur.Type, undoEdit(ctx, tx, cur, act)
	}
	return cur.Type, nil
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
	before, ok := act.Changes["before"]
	if !ok {
		return domain.Invalid("id", "no prior snapshot to restore")
	}
	b, err := json.Marshal(before)
	if err != nil {
		return err
	}
	var snap entitySnapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		return err
	}
	t, err := domain.LookupType(cur.Type)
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
	cur.Title = snap.Title
	cur.Body = snap.Body
	cur.Properties = t.KnownProperties(snap.Properties)
	cur.KeepWithheld(t.KnownProperties(act.Withheld()))
	cur.ParentID = snap.ParentID
	cur.Locked = snap.Locked
	return tx.UpdateEntity(ctx, cur, nil)
}
