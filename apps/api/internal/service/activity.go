package service

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Service) ListActivity(ctx context.Context, of domain.ActivityFilter, limit, offset int) ([]domain.Activity, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if of.Action != "" && of.Action != domain.ActionCreated && of.Action != domain.ActionUpdated && of.Action != domain.ActionDeleted {
		return nil, domain.Invalid("action", "unknown action %q", of.Action)
	}
	list, err := view.ListActivity(ctx, of, limit, offset)
	if err != nil {
		return nil, err
	}
	return list, tellChanges(ctx, view, list)
}

var (
	errVersionGone = domain.Invalid("id", "that version of the file is no longer kept")
	errCannotUndo  = domain.Invalid("id", "activity cannot be undone")
)

const typingGoesOn = 10 * time.Minute

func recordEdit(ctx context.Context, tx *store.Tx, cur *domain.Entity, before entitySnapshot, details map[string]any) error {
	if tx.Who().IsOwner() && details == nil && onlyWordsDiffer(before, snapshotEntity(cur)) {
		last, err := stillTyping(ctx, tx, cur.ID, before)
		if err != nil {
			return err
		}
		if last != nil {
			return tx.RenewActivity(ctx, last.ID, cur.Title)
		}
	}
	changes := subject(cur)
	changes.Before, changes.MetadataBefore = before, details
	return tx.Record(ctx, &cur.ID, domain.ActionUpdated, changes)
}

func stillTyping(ctx context.Context, tx *store.Tx, id uuid.UUID, before entitySnapshot) (*domain.Activity, error) {
	last, err := tx.LatestActivity(ctx, id)
	if err != nil || last == nil {
		return nil, err
	}
	who, changes := tx.Who().Actor, domain.Read[domain.Changes](last.Changes)
	was, edited := snapshotIn(last)
	if last.Action != domain.ActionUpdated || last.ActorKind != who.Kind || last.ActorID != who.ID || last.UndoneAt != nil ||
		time.Since(last.CreatedAt) > typingGoesOn || changes.Undo || changes.MetadataBefore != nil || !edited || !onlyWordsDiffer(was, before) {
		return nil, nil
	}
	hidden, err := tx.AnyLocked(ctx, &id)
	if err != nil || hidden != changes.Locked {
		return nil, err
	}
	if undone, err := tx.UndoneSince(ctx, id, last.CreatedAt); err != nil || undone {
		return nil, err
	}
	return last, nil
}

func onlyWordsDiffer(a, b entitySnapshot) bool {
	return maps.EqualFunc(withoutPlace(a), withoutPlace(b), reflect.DeepEqual) && same(a.ParentID, b.ParentID) && a.Locked == b.Locked
}

func withoutPlace(e entitySnapshot) map[string]any {
	props := maps.Clone(e.Properties)
	delete(props, "read_to")
	return props
}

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
	changes := domain.Read[domain.Changes](act.Changes)
	if changes.Rotated != 0 && act.EntityID != nil {
		_, err := s.rotate(ctx, *act.EntityID, -changes.Rotated, func(tx *store.Tx) error {
			_, err := claimUndo(ctx, tx, activityID)
			return err
		})
		return err
	}
	if changes.ContentBefore != nil {
		if kept, err := s.storage.Files().Has(ctx, changes.ContentBefore.Key); err != nil {
			return err
		} else if !kept {
			return errVersionGone
		}
	}
	topic, id := live.Settings, uuid.Nil
	err = s.library.Change(ctx, func(tx *store.Tx) error {
		act, err := claimUndo(ctx, tx, activityID)
		if err != nil {
			return err
		}
		if act.EntityID == nil {
			return undoSetting(ctx, tx, act)
		}
		id = *act.EntityID
		typ, err := undoEntity(ctx, tx, id, act)
		topic = live.Topic(typ)
		return err
	})
	if err != nil {
		return err
	}
	if topic == live.Topic(domain.TypeFile) {
		s.nudgeFiles()
	}
	s.announce(topic, id, nil, live.Undone)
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
	changes := domain.Read[domain.Changes](act.Changes)
	if _, known := knownSettings[changes.Setting]; !known {
		return errCannotUndo
	}
	return changeSetting(ctx, tx, changes.Setting, changes.Before)
}

func undoEntity(ctx context.Context, tx *store.Tx, id uuid.UUID, act *domain.Activity) (domain.Type, error) {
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
		_, err := trash(ctx, tx, cur)
		return cur.Type, err
	case domain.ActionDeleted:
		_, err := restore(ctx, tx, id, &act.ID)
		return cur.Type, err
	case domain.ActionUpdated:
		changes := domain.Read[domain.Changes](act.Changes)
		switch {
		case changes.Restored:
			_, err := trash(ctx, tx, cur)
			return cur.Type, err
		case changes.TracksBefore != nil:
			return cur.Type, undoMembers(ctx, tx, cur, tracksOf, slotsBefore(changes.TracksBefore))
		case changes.SeriesBefore != nil:
			return cur.Type, undoMembers(ctx, tx, cur, titlesOf, slotsBefore(changes.SeriesBefore))
		case changes.ContentBefore != nil:
			return cur.Type, undoFileContent(ctx, tx, cur, *changes.ContentBefore)
		}
		return cur.Type, undoEdit(ctx, tx, cur, act)
	}
	return cur.Type, errCannotUndo
}

func slotsBefore(before []domain.MemberBefore) []slot {
	out := make([]slot, len(before))
	for i, m := range before {
		out[i] = slot{id: m.ID, label: m.Label, pos: float64(i + 1)}
		if m.Position != nil {
			out[i].pos = *m.Position
		}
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
	if statusOf(cur.Properties) != domain.StatusDone {
		delete(cur.Properties, finishedOn)
	}
	cur.KeepWithheld(t.KnownProperties(act.Withheld()))
	cur.ParentID = snap.ParentID
	cur.Locked = snap.Locked
	if err := tx.UpdateEntity(ctx, cur, nil); err != nil {
		return err
	}
	changes := subject(cur)
	changes.Before, changes.Undo = was, true
	if fields := domain.Read[domain.Changes](act.Changes).MetadataBefore; fields != nil {
		if changes.MetadataBefore, err = patchMetadata(ctx, tx, cur.ID, fields); err != nil {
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
	next, err := tx.NextEdits(ctx, []uuid.UUID{act.ID})
	if err != nil {
		return now, err
	}
	if edit, edited := next[act.ID]; edited {
		if after, ok = snapshotIn(&edit); !ok {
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
	before := domain.Read[domain.Changes](act.Changes).Before
	b, err := json.Marshal(before)
	return snap, err == nil && before != nil && json.Unmarshal(b, &snap) == nil
}

func same[T comparable](a, b *T) bool { return a == b || (a != nil && b != nil && *a == *b) }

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
