package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type SeriesChange struct {
	Replace    []SeriesEntryInput
	ReplaceAll bool
	Add        []SeriesEntryInput
	Move       []SeriesMove
	Remove     []uuid.UUID
}

type SeriesMove struct {
	ID       uuid.UUID
	Position *float64
	Label    *string
}

type SeriesMemberChange struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Change   string    `json:"change"`
	Position *float64  `json:"position,omitempty"`
	Label    string    `json:"label,omitempty"`
	Note     string    `json:"note,omitempty"`
}

type SeriesChangeResult struct {
	ID      uuid.UUID            `json:"id"`
	Title   string               `json:"title"`
	Members int                  `json:"members"`
	Changes []SeriesMemberChange `json:"changes,omitempty"`
	Notes   []string             `json:"notes,omitempty"`
}

func (s *Service) ChangeSeries(ctx context.Context, seriesID uuid.UUID, ch SeriesChange) (*SeriesChangeResult, error) {
	res := &SeriesChangeResult{ID: seriesID}
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		ser, err := tx.GetEntity(ctx, seriesID, false)
		if err != nil {
			return err
		}
		if ser.Type != "series" {
			return domain.Invalid("id", "not a series")
		}
		res.Title = ser.Title
		kind, _ := ser.Properties["kind"].(string)

		lookup := func(field string, id uuid.UUID) (*domain.Entity, error) {
			item, err := tx.GetEntity(ctx, id, false)
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.Invalid(field, "item %s not found", id)
			} else if err != nil {
				return nil, err
			}
			if item.Type != kind {
				return nil, domain.Invalid(field, "%q is a %s, expected %s", item.Title, item.Type, kind)
			}
			return item, nil
		}
		otherSeries := func(id uuid.UUID) (string, error) {
			in, err := tx.SeriesOf(ctx, []uuid.UUID{id})
			if err != nil {
				return "", err
			}
			var names []string
			for _, m := range in[id] {
				if m.SeriesID != seriesID {
					names = append(names, strconv.Quote(m.Title))
				}
			}
			if len(names) == 0 {
				return "", nil
			}
			return "also in series " + strings.Join(names, ", "), nil
		}

		old, err := listSlots(ctx, tx, seriesID, domain.RelationInSeries, hiddenOrTrashed)
		if err != nil {
			return err
		}
		before := make([]map[string]any, 0, len(old))
		for _, sl := range old {
			before = append(before, map[string]any{"id": sl.id.String(), "position": sl.pos, "label": sl.label})
		}

		var final []slot
		if ch.ReplaceAll {
			final, err = replaceSeries(old, ch.Replace, lookup, otherSeries, res)
		} else {
			final, err = editSeries(old, ch, lookup, otherSeries, res)
		}
		if err != nil {
			return err
		}
		for _, sl := range final {
			if !sl.hidden {
				res.Members++
			}
		}
		if err := storeSlots(ctx, tx, seriesID, domain.RelationInSeries, final); err != nil {
			return err
		}
		return tx.Record(ctx, &seriesID, domain.ActionUpdated, map[string]any{"type": ser.Type, "title": ser.Title, "series_before": before})
	})
	if err != nil {
		return nil, err
	}
	s.publish("series", seriesID, nil, domain.ActionUpdated)
	return res, nil
}

type seriesLookup func(field string, id uuid.UUID) (*domain.Entity, error)

func replaceSeries(old []slot, entries []SeriesEntryInput, lookup seriesLookup, otherSeries func(uuid.UUID) (string, error), res *SeriesChangeResult) ([]slot, error) {
	explicit := false
	seen := map[uuid.UUID]bool{}
	var vis []slot
	for i, entry := range entries {
		if seen[entry.ID] {
			res.Notes = append(res.Notes, fmt.Sprintf("%s was given more than once; the first one counts", entry.ID))
			continue
		}
		item, err := lookup("items", entry.ID)
		if err != nil {
			return nil, err
		}
		seen[entry.ID] = true
		pos := float64(i + 1)
		if entry.Position != nil {
			pos = *entry.Position
			explicit = true
		}
		vis = append(vis, slot{id: entry.ID, title: item.Title, pos: pos, label: strings.TrimSpace(entry.Label)})
	}
	final := arrange(old, vis, explicit)

	was := map[uuid.UUID]slot{}
	for _, m := range old {
		if !m.hidden {
			was[m.id] = m
		}
	}
	for _, sl := range final {
		if sl.hidden {
			continue
		}
		pos := sl.pos
		prev, ok := was[sl.id]
		switch {
		case !ok:
			c := SeriesMemberChange{ID: sl.id, Title: sl.title, Change: "added", Position: &pos, Label: sl.label}
			note, err := otherSeries(sl.id)
			if err != nil {
				return nil, err
			}
			c.Note = note
			res.Changes = append(res.Changes, c)
		case prev.pos != sl.pos:
			res.Changes = append(res.Changes, SeriesMemberChange{ID: sl.id, Title: sl.title, Change: "moved", Position: &pos, Label: sl.label})
		case prev.label != sl.label:
			res.Changes = append(res.Changes, SeriesMemberChange{ID: sl.id, Title: sl.title, Change: "relabeled", Position: &pos, Label: sl.label})
		}
		delete(was, sl.id)
	}
	for _, m := range old {
		if _, gone := was[m.id]; gone {
			res.Changes = append(res.Changes, SeriesMemberChange{ID: m.id, Title: m.title, Change: "removed"})
		}
	}
	return final, nil
}

func editSeries(all []slot, ch SeriesChange, lookup seriesLookup, otherSeries func(uuid.UUID) (string, error), res *SeriesChangeResult) ([]slot, error) {
	find := func(id uuid.UUID) int {
		for i, m := range all {
			if m.id == id && !m.hidden {
				return i
			}
		}
		return -1
	}
	missing := 0
	notIn := func(id uuid.UUID) {
		missing++
		res.Notes = append(res.Notes, fmt.Sprintf("%s is not in this series", id))
	}
	placeAt := func(i int, pos float64) {
		for j := range all {
			if j != i && !all[j].locked && all[j].pos == pos {
				for k := range all {
					if k != i && all[k].pos >= pos {
						all[k].pos++
					}
				}
				break
			}
		}
		all[i].pos = pos
	}

	for _, id := range ch.Remove {
		i := find(id)
		if i < 0 {
			notIn(id)
			continue
		}
		res.Changes = append(res.Changes, SeriesMemberChange{ID: id, Title: all[i].title, Change: "removed"})
		all = append(all[:i], all[i+1:]...)
	}
	for _, entry := range ch.Move {
		if entry.Position == nil && entry.Label == nil {
			return nil, domain.Invalid("move", "give %s a position or a label", entry.ID)
		}
		i := find(entry.ID)
		if i < 0 {
			notIn(entry.ID)
			continue
		}
		change := "relabeled"
		if entry.Position != nil {
			placeAt(i, *entry.Position)
			change = "moved"
		}
		if entry.Label != nil {
			all[i].label = strings.TrimSpace(*entry.Label)
		}
		pos := all[i].pos
		res.Changes = append(res.Changes, SeriesMemberChange{ID: entry.ID, Title: all[i].title, Change: change, Position: &pos, Label: all[i].label})
	}
	for _, entry := range ch.Add {
		item, err := lookup("add", entry.ID)
		if err != nil {
			return nil, err
		}
		if i := find(entry.ID); i >= 0 {
			res.Notes = append(res.Notes, fmt.Sprintf("%q is already in this series at position %s; use move to change it", item.Title, formatPosition(all[i].pos)))
			continue
		}
		pos := 1.0
		for _, m := range all {
			if !m.locked {
				pos = max(pos, m.pos+1)
			}
		}
		all = append(all, slot{id: entry.ID, title: item.Title, pos: pos, label: strings.TrimSpace(entry.Label)})
		if entry.Position != nil {
			placeAt(len(all)-1, *entry.Position)
		}
		note, err := otherSeries(entry.ID)
		if err != nil {
			return nil, err
		}
		p := all[len(all)-1].pos
		res.Changes = append(res.Changes, SeriesMemberChange{ID: entry.ID, Title: item.Title, Change: "added", Position: &p, Label: all[len(all)-1].label, Note: note})
	}
	if missing > 0 && missing == len(ch.Remove)+len(ch.Move)+len(ch.Add) {
		return nil, domain.Invalid("", "%s", strings.Join(res.Notes, "; "))
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].pos < all[j].pos })
	return all, nil
}

func formatPosition(p float64) string {
	return strconv.FormatFloat(p, 'f', -1, 64)
}
