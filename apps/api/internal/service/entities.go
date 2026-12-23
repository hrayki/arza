package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type CreateEntityInput struct {
	ID         *uuid.UUID     `json:"id,omitempty" doc:"Chosen by the client, so that asking again after a lost answer makes nothing twice: the item made the first time is the answer. Only the owner can choose one."`
	Type       domain.Type    `json:"type"`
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

func (s *Service) CreateEntity(ctx context.Context, in CreateEntityInput) (*domain.Entity, error) {
	var e *domain.Entity
	made := false
	if err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		if in.ID != nil {
			if !tx.Who().SeesLocked() {
				return domain.ErrForbidden
			}
			e, err = tx.GetEntity(ctx, *in.ID, true)
			if err == nil && e.Type != in.Type {
				return domain.Invalid("id", "belongs to another item")
			}
			if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		e, err = createEntity(ctx, tx, in)
		made = true
		return err
	}); err != nil {
		return nil, err
	}
	if made {
		s.publish(e.Type, e.ID, e.ParentID, live.Created)
	}
	return e, nil
}

func createEntity(ctx context.Context, tx *store.Tx, in CreateEntityInput) (*domain.Entity, error) {
	t, err := domain.LookupType(in.Type)
	if err != nil {
		return nil, err
	}
	if t.Managed {
		return nil, domain.Invalid("type", "%s items are managed automatically", t.Name)
	}
	if in.Locked && !tx.Who().SeesLocked() {
		return nil, domain.ErrForbidden
	}
	props, err := t.ApplyProperties(map[string]any{}, in.Properties)
	if err != nil {
		return nil, err
	}
	if in.Body != nil && *in.Body != "" && !t.HasBody {
		return nil, domain.Invalid("body", "%s items have no body", t.Name)
	}
	var body *string
	if t.HasBody {
		b := ""
		if in.Body != nil {
			b = *in.Body
		}
		body = &b
	}
	id := domain.NewID()
	if in.ID != nil {
		id = *in.ID
	}
	e := &domain.Entity{
		ID:         id,
		Type:       t.Name,
		Title:      strings.TrimSpace(in.Title),
		Body:       body,
		Properties: props,
		ParentID:   in.ParentID,
		Metadata:   map[string]any{},
		Locked:     in.Locked,
	}
	if in.ParentID != nil {
		parent, err := tx.GetEntity(ctx, *in.ParentID, false)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.Invalid("parent_id", "parent not found")
		} else if err != nil {
			return nil, err
		}
		if !t.AllowsParent(parent.Type) {
			return nil, domain.Invalid("parent_id", "%s cannot be placed inside %s", t.Name, parent.Type)
		}
	}
	if err := tx.InsertEntity(ctx, e); err != nil {
		return nil, err
	}
	if err := tx.Record(ctx, &e.ID, domain.ActionCreated, subject(e)); err != nil {
		return nil, err
	}
	return tx.GetEntity(ctx, e.ID, false)
}

func subject(e *domain.Entity) domain.Changes {
	return domain.Changes{Type: domain.Subject(e.Type), Title: e.Title}
}

func isBuiltinFolder(e *domain.Entity) bool {
	return e.Type == domain.TypeFileFolder && domain.Read[domain.FileFolderMetadata](e.Metadata).Builtin != ""
}

func (s *Service) GetEntity(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.GetEntity(ctx, id, false)
}

func (s *Service) UpdateEntity(ctx context.Context, id uuid.UUID, in UpdateEntityInput) (*domain.Entity, error) {
	return s.changeParts(ctx, in.parts(), func(tx *store.Tx) (*domain.Entity, error) { return updateEntity(ctx, tx, id, in) })
}

func (in UpdateEntityInput) parts() []live.Part {
	var out []live.Part
	for part, given := range map[live.Part]bool{
		live.Title: in.Title != nil, live.Body: in.Body != nil, live.Properties: len(in.Properties) > 0,
		live.Place: in.MoveTo != nil || in.ClearParent, live.Locked: in.Locked != nil,
	} {
		if given {
			out = append(out, part)
		}
	}
	slices.Sort(out)
	return out
}

func (s *Service) changeEntity(ctx context.Context, change func(tx *store.Tx) (*domain.Entity, error)) (*domain.Entity, error) {
	return s.changeParts(ctx, nil, change)
}

func (s *Service) changeParts(ctx context.Context, parts []live.Part, change func(tx *store.Tx) (*domain.Entity, error)) (*domain.Entity, error) {
	var e *domain.Entity
	err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		e, err = change(tx)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.tell(live.Event{Type: live.Topic(e.Type), Action: live.Updated, Version: e.Version, Fields: parts}, e.ID, e.ParentID)
	return e, nil
}

func updateEntity(ctx context.Context, tx *store.Tx, id uuid.UUID, in UpdateEntityInput) (*domain.Entity, error) {
	return updateRecording(ctx, tx, id, in, nil)
}

func updateRecording(ctx context.Context, tx *store.Tx, id uuid.UUID, in UpdateEntityInput, details map[string]any) (*domain.Entity, error) {
	if in.Locked != nil && !tx.Who().SeesLocked() {
		return nil, domain.ErrForbidden
	}
	cur, err := tx.GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	t, err := domain.LookupType(cur.Type)
	if err != nil {
		return nil, err
	}
	if isBuiltinFolder(cur) && (in.Title != nil || in.MoveTo != nil || in.ClearParent) {
		return nil, domain.Invalid("id", "built-in folders cannot be renamed or moved")
	}
	before := snapshotEntity(cur)

	if in.Title != nil {
		cur.Title = strings.TrimSpace(*in.Title)
	}
	if in.Body != nil && t.HasBody {
		b := *in.Body
		cur.Body = &b
	} else if in.Body != nil && *in.Body != "" {
		return nil, domain.Invalid("body", "%s items have no body", t.Name)
	}
	if len(in.Properties) > 0 {
		if cur.Properties, err = t.ApplyProperties(cur.Properties, in.Properties); err != nil {
			return nil, err
		}
		if err := keepFinishedDay(ctx, tx, t, statusOf(before.Properties), cur.Properties); err != nil {
			return nil, err
		}
	}
	if in.ClearParent {
		cur.ParentID = nil
	} else if in.MoveTo != nil {
		if *in.MoveTo == cur.ID {
			return nil, domain.Invalid("move_to", "cannot move an item into itself")
		}
		parent, err := tx.GetEntity(ctx, *in.MoveTo, false)
		if errors.Is(err, domain.ErrNotFound) {
			return nil, domain.Invalid("move_to", "target folder not found")
		} else if err != nil {
			return nil, err
		}
		if !t.AllowsParent(parent.Type) {
			return nil, domain.Invalid("move_to", "%s cannot be moved into %s", t.Name, parent.Type)
		}
		if inside, err := tx.IsAncestor(ctx, cur.ID, parent.ID); err != nil {
			return nil, err
		} else if inside {
			return nil, domain.Invalid("move_to", "cannot move a folder into one of its own folders")
		}
		cur.ParentID = in.MoveTo
	}
	if in.Locked != nil {
		cur.Locked = *in.Locked
	}
	if err := tx.UpdateEntity(ctx, cur, in.ExpectedVersion); err != nil {
		return nil, err
	}
	if cur.Type == domain.TypeTask && domain.Read[domain.TaskMetadata](cur.Metadata).RepeatDay != 0 {
		was, now := domain.Read[domain.TaskProperties](before.Properties), domain.Read[domain.TaskProperties](cur.Properties)
		if was.DueDate != now.DueDate || was.Repeat != now.Repeat {
			if err := tx.ChangeMetadata(ctx, id, domain.Edit(func(t *domain.TaskMetadata) error { t.RepeatDay = 0; return nil })); err != nil {
				return nil, err
			}
		}
	}
	if err := recordEdit(ctx, tx, cur, before, details); err != nil {
		return nil, err
	}
	return tx.GetEntity(ctx, id, false)
}

const finishedOn = "finished_on"

func keepFinishedDay(ctx context.Context, tx *store.Tx, t *domain.EntityType, was domain.Status, props map[string]any) error {
	if _, has := t.Properties.Field(finishedOn); !has {
		return nil
	}
	if statusOf(props) != domain.StatusDone {
		delete(props, finishedOn)
		return nil
	}
	if was == domain.StatusDone || props[finishedOn] != nil {
		return nil
	}
	raw, err := tx.GetSettings(ctx)
	if err != nil {
		return err
	}
	props[finishedOn] = time.Now().In(zoneIn(domain.Read[Settings](raw))).Format(time.DateOnly)
	return nil
}

type Deleted struct {
	Inside int `json:"inside" doc:"How many items were inside it and went along."`
}

func (s *Service) DeleteEntity(ctx context.Context, id uuid.UUID) (*Deleted, error) {
	var e *domain.Entity
	gone := &Deleted{}
	err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		if e, err = tx.GetEntity(ctx, id, false); err != nil {
			return err
		}
		if isBuiltinFolder(e) {
			return domain.Invalid("id", "built-in folders cannot be deleted")
		}
		along, err := trash(ctx, tx, e)
		gone.Inside = len(along)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.publish(e.Type, id, e.ParentID, live.Deleted)
	return gone, nil
}

func trash(ctx context.Context, tx *store.Tx, e *domain.Entity) ([]uuid.UUID, error) {
	along, err := tx.Trash(ctx, e.ID)
	if err != nil {
		return nil, err
	}
	changes := subject(e)
	changes.Cascade = along
	return along, tx.Record(ctx, &e.ID, domain.ActionDeleted, changes)
}

func restore(ctx context.Context, tx *store.Tx, id uuid.UUID, deletion *uuid.UUID) (*domain.Entity, error) {
	if err := tx.Restore(ctx, id, deletion); err != nil {
		if live, _ := tx.IsLive(ctx, id); errors.Is(err, domain.ErrNotFound) && live {
			return nil, domain.Invalid("id", "it is not in the trash")
		}
		return nil, err
	}
	e, err := tx.GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	changes := subject(e)
	changes.Restored = true
	return e, tx.Record(ctx, &id, domain.ActionUpdated, changes)
}

func (s *Service) ListEntities(ctx context.Context, f domain.ListFilter) ([]domain.EntitySummary, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if err := knownTypes(f.Types); err != nil {
		return nil, err
	}
	return view.ListEntities(ctx, f)
}

const (
	defaultPage = 100
	largestPage = 500
)

func pageOf(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultPage
	}
	return min(limit, largestPage), max(0, offset)
}

func pageIn[T any](all []T, limit, offset int) []T {
	limit, offset = pageOf(limit, offset)
	all = all[min(offset, len(all)):]
	return all[:min(limit, len(all))]
}

func knownTypes(names []domain.Type) error {
	for _, name := range names {
		if _, err := domain.LookupType(name); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Search(ctx context.Context, query string, types []domain.Type, kind domain.FileKind, limit int) ([]domain.EntitySummary, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if err := knownTypes(types); err != nil {
		return nil, err
	}
	found, err := view.SearchEntities(ctx, query, types, kind, limit)
	if err != nil || kind != "" || (len(types) > 0 && !slices.Contains(types, domain.TypeArticle)) {
		return found, err
	}
	saved, err := s.savedFrom(ctx, view, query)
	if err != nil || saved == nil {
		return found, err
	}
	others := slices.DeleteFunc(found, func(e domain.EntitySummary) bool { return e.ID == saved.ID })
	found = append([]domain.EntitySummary{*saved}, others...)
	if limit > 0 {
		found = found[:min(limit, len(found))]
	}
	return found, nil
}

func (s *Service) savedFrom(ctx context.Context, view *store.Queries, address string) (*domain.EntitySummary, error) {
	link, err := catalog.CanonicalURL(address)
	if err != nil {
		return nil, nil
	}
	known, err := view.FindByExternalID(ctx, s.providerFor(catalog.KindArticle).Name(), link)
	if err != nil || known == nil {
		return nil, err
	}
	items, err := view.SummariesOf(ctx, []uuid.UUID{known.ID})
	if err != nil {
		return nil, err
	}
	if item, ok := items[known.ID]; ok {
		return &item, nil
	}
	return nil, nil
}

func (s *Service) editBody(ctx context.Context, id uuid.UUID, in FileEditInput) (*domain.Entity, error) {
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		cur, err := tx.GetEntity(ctx, id, false)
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
		if in.Mode == "overwrite" {
			return nil, domain.Invalid("mode", "mode must be replace, append, or prepend")
		}
		next, err := applyTextEdit(body, in, "body")
		if err != nil {
			return nil, err
		}
		return updateEntity(ctx, tx, id, UpdateEntityInput{Body: &next, ExpectedVersion: in.Version})
	})
}

func (s *Service) ListTrash(ctx context.Context, types []domain.Type, limit, offset int) ([]domain.EntitySummary, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if err := knownTypes(types); err != nil {
		return nil, err
	}
	return view.ListTrash(ctx, types, limit, offset)
}

func (s *Service) RestoreEntity(ctx context.Context, id uuid.UUID) (*domain.Entity, error) {
	return s.changeEntity(ctx, func(tx *store.Tx) (*domain.Entity, error) {
		return restoreLast(ctx, tx, id)
	})
}

func restoreLast(ctx context.Context, tx *store.Tx, id uuid.UUID) (*domain.Entity, error) {
	deletion, err := tx.LastDeletion(ctx, id)
	if err != nil {
		return nil, err
	}
	e, err := restore(ctx, tx, id, deletion)
	if err != nil || deletion == nil {
		return e, err
	}
	return e, tx.MarkActivityUndone(ctx, *deletion)
}

func (s *Service) PinnedNotes(ctx context.Context) ([]domain.Entity, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.PinnedNotes(ctx)
}

func applyTextEdit(body string, in FileEditInput, where string) (string, error) {
	if in.Mode != "" && in.Mode != "replace" {
		switch {
		case in.OldText != "" || in.ReplaceAll:
			return "", domain.Invalid("mode", "old_text and replace_all only go with mode replace")
		case in.NewText == "":
			return "", domain.Invalid("new_text", "there is no text to write")
		}
	}
	switch in.Mode {
	case "append":
		if body == "" || strings.HasSuffix(body, "\n") {
			return body + in.NewText, nil
		}
		return body + "\n" + in.NewText, nil
	case "prepend":
		if body == "" || strings.HasSuffix(in.NewText, "\n") {
			return in.NewText + body, nil
		}
		return in.NewText + "\n" + body, nil
	case "overwrite":
		return in.NewText, nil
	case "", "replace":
		if in.OldText == "" {
			return "", domain.Invalid("old_text", "old_text is required for replace mode (or use mode append/prepend)")
		}
		count := strings.Count(body, in.OldText)
		if count == 0 {
			return "", domain.Invalid("old_text", "text not found in %s", where)
		}
		if count > 1 && !in.ReplaceAll {
			return "", domain.Invalid("old_text", "text appears %d times in %s; provide more context or set replace_all=true", count, where)
		}
		return strings.ReplaceAll(body, in.OldText, in.NewText), nil
	}
	return "", domain.Invalid("mode", "mode must be replace, append, or prepend")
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
		Properties: e.StoredProperties(),
		ParentID:   e.ParentID,
		Locked:     e.Locked,
	}
}

func seenSnapshot(e *domain.Entity) entitySnapshot {
	seen := snapshotEntity(e)
	seen.Properties = e.Properties
	return seen
}
