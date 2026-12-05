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
	Move       []SeriesEntryInput
	Remove     []uuid.UUID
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

type seriesSlot struct {
	id     uuid.UUID
	title  string
	pos    float64
	label  string
	hidden bool
}

func (s *Service) ChangeSeries(ctx context.Context, seriesID uuid.UUID, ch SeriesChange) (*SeriesChangeResult, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &seriesID); err != nil {
		return nil, err
	}
	res := &SeriesChangeResult{ID: seriesID}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		ser, err := q.GetEntity(ctx, seriesID, false)
		if err != nil || ser.Type != "series" {
			return domain.ErrNotFound
		}
		res.Title = ser.Title
		kind, _ := ser.Properties["kind"].(string)

		hiddenFrom := func(id uuid.UUID) (bool, error) {
			if gone, err := q.IsDeleted(ctx, id); err != nil || gone {
				return gone, err
			}
			if !p.IsAI() {
				return false, nil
			}
			return q.IsLockedOrInLockedFolder(ctx, id)
		}
		lookup := func(field string, id uuid.UUID) (*domain.Entity, error) {
			item, err := q.GetEntity(ctx, id, false)
			if errors.Is(err, domain.ErrNotFound) {
				return nil, domain.Invalid(field, "item %s not found", id)
			} else if err != nil {
				return nil, err
			}
			if hidden, err := hiddenFrom(id); err != nil {
				return nil, err
			} else if hidden {
				return nil, domain.Invalid(field, "item %s not found", id)
			}
			if item.Type != kind {
				return nil, domain.Invalid(field, "%q is a %s, expected %s", item.Title, item.Type, kind)
			}
			return item, nil
		}
		otherSeries := func(id uuid.UUID) (string, error) {
			rels, err := q.ListRelations(ctx, id)
			if err != nil {
				return "", err
			}
			var names []string
			for _, r := range rels {
				if r.Type != domain.RelationInSeries || r.TargetID != id || r.SourceID == seriesID {
					continue
				}
				if hidden, err := hiddenFrom(r.SourceID); err != nil {
					return "", err
				} else if hidden {
					continue
				}
				if other, err := q.GetEntity(ctx, r.SourceID, false); err == nil {
					names = append(names, strconv.Quote(other.Title))
				}
			}
			if len(names) == 0 {
				return "", nil
			}
			return "also in series " + strings.Join(names, ", "), nil
		}

		rels, err := q.ListRelations(ctx, seriesID)
		if err != nil {
			return err
		}
		var old []seriesSlot
		before := make([]map[string]any, 0)
		for _, r := range rels {
			if r.Type != domain.RelationInSeries || r.SourceID != seriesID {
				continue
			}
			pos := 0.0
			if r.Position != nil {
				pos = *r.Position
			}
			before = append(before, map[string]any{"id": r.TargetID.String(), "position": pos, "label": r.Label})
			hidden, err := hiddenFrom(r.TargetID)
			if err != nil {
				return err
			}
			title := ""
			if e, err := q.GetEntity(ctx, r.TargetID, true); err == nil {
				title = e.Title
			}
			old = append(old, seriesSlot{id: r.TargetID, title: title, pos: pos, label: r.Label, hidden: hidden})
		}
		sort.SliceStable(old, func(i, j int) bool { return old[i].pos < old[j].pos })

		var final []seriesSlot
		if ch.ReplaceAll {
			final, err = replaceSeries(old, ch.Replace, lookup, otherSeries, res)
		} else {
			final, err = editSeries(old, ch, lookup, otherSeries, res)
		}
		if err != nil {
			return err
		}

		targets := make([]store.LabeledTarget, 0, len(final))
		for _, sl := range final {
			targets = append(targets, store.LabeledTarget{TargetID: sl.id, Position: sl.pos, Label: sl.label})
			if !sl.hidden {
				res.Members++
			}
		}
		if err := q.ReplaceLabeledRelations(ctx, seriesID, domain.RelationInSeries, targets); err != nil {
			return err
		}
		return q.RecordActivity(ctx, domain.Activity{
			EntityID: &seriesID, ActorKind: p.Actor.Kind, ActorID: p.Actor.ID, ActorLabel: p.Actor.Label,
			Action:  domain.ActionUpdated,
			Changes: map[string]any{"type": ser.Type, "title": ser.Title, "series_before": before},
		})
	})
	if err != nil {
		return nil, err
	}
	s.publish("series", seriesID, nil, domain.ActionUpdated)
	return res, nil
}

type seriesLookup func(field string, id uuid.UUID) (*domain.Entity, error)

func replaceSeries(old []seriesSlot, entries []SeriesEntryInput, lookup seriesLookup, otherSeries func(uuid.UUID) (string, error), res *SeriesChangeResult) ([]seriesSlot, error) {
	explicit := false
	seen := map[uuid.UUID]bool{}
	var vis []seriesSlot
	for i, entry := range entries {
		if seen[entry.ID] {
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
		vis = append(vis, seriesSlot{id: entry.ID, title: item.Title, pos: pos, label: strings.TrimSpace(entry.Label)})
	}
	sort.SliceStable(vis, func(i, j int) bool { return vis[i].pos < vis[j].pos })

	final := append([]seriesSlot{}, vis...)
	for i, m := range old {
		if !m.hidden {
			continue
		}
		at := min(i, len(final))
		final = append(final[:at], append([]seriesSlot{m}, final[at:]...)...)
	}
	if len(vis) > 0 && !explicit {
		for i := range final {
			final[i].pos = float64(i + 1)
		}
	} else if len(vis) > 0 {
		for i := 0; i < len(final); {
			if !final[i].hidden {
				i++
				continue
			}
			j := i
			for j < len(final) && final[j].hidden {
				j++
			}
			var lo, hi *float64
			if i > 0 {
				lo = &final[i-1].pos
			}
			if j < len(final) {
				hi = &final[j].pos
			}
			n := j - i
			for k := 0; k < n; k++ {
				switch {
				case lo == nil:
					final[i+k].pos = *hi - float64(n-k)
				case hi == nil:
					final[i+k].pos = *lo + float64(k+1)
				case *hi > *lo:
					final[i+k].pos = *lo + (*hi-*lo)*float64(k+1)/float64(n+1)
				default:
					final[i+k].pos = *lo
				}
			}
			i = j
		}
	}

	was := map[uuid.UUID]seriesSlot{}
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

func editSeries(all []seriesSlot, ch SeriesChange, lookup seriesLookup, otherSeries func(uuid.UUID) (string, error), res *SeriesChangeResult) ([]seriesSlot, error) {
	find := func(id uuid.UUID) int {
		for i, m := range all {
			if m.id == id && !m.hidden {
				return i
			}
		}
		return -1
	}
	notIn := func(id uuid.UUID) {
		res.Notes = append(res.Notes, fmt.Sprintf("%s is not in this series", id))
	}
	placeAt := func(i int, pos float64) {
		for j := range all {
			if j != i && all[j].pos == pos {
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
		if label := strings.TrimSpace(entry.Label); label != "" {
			all[i].label = label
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
			pos = max(pos, m.pos+1)
		}
		all = append(all, seriesSlot{id: entry.ID, title: item.Title, pos: pos, label: strings.TrimSpace(entry.Label)})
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
	sort.SliceStable(all, func(i, j int) bool { return all[i].pos < all[j].pos })
	return all, nil
}

func formatPosition(p float64) string {
	return strconv.FormatFloat(p, 'f', -1, 64)
}
