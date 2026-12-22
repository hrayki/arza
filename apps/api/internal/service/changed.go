package service

import (
	"cmp"
	"context"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type difference struct {
	what     string
	was, now any
}

func tellChanges(ctx context.Context, view *store.Queries, list []domain.Activity) error {
	found := make([][]difference, len(list))
	was := map[int]entitySnapshot{}
	var edits, items []uuid.UUID
	for i, act := range list {
		changes := domain.Read[domain.Changes](act.Changes)
		if changes.Setting != "" {
			found[i] = []difference{{changes.Setting, changes.Before, changes.After}}
			continue
		}
		if act.Action != domain.ActionUpdated || act.EntityID == nil {
			continue
		}
		if whole, ok := wholeChange(changes); ok {
			found[i] = []difference{whole}
		} else if before, ok := snapshotIn(&act); ok {
			was[i], edits, items = before, append(edits, act.ID), append(items, *act.EntityID)
		}
	}
	next, err := view.NextEdits(ctx, edits)
	if err != nil {
		return err
	}
	now, err := view.EntitiesOf(ctx, items)
	if err != nil {
		return err
	}
	for i, before := range was {
		after, ok := entitySnapshot{}, false
		if edit, edited := next[list[i].ID]; edited {
			after, ok = snapshotIn(&edit)
		}
		if !ok {
			cur, known := now[*list[i].EntityID]
			if !known {
				continue
			}
			after = snapshotEntity(&cur)
		}
		found[i] = differences(before, after)
		if len(found[i]) == 0 && list[i].Changes["metadata_before"] != nil {
			found[i] = []difference{{what: "details"}}
		}
	}
	return sayIn(ctx, view, list, found)
}

func wholeChange(c domain.Changes) (difference, bool) {
	switch {
	case c.Restored:
		return difference{what: "restored"}, true
	case c.Rotated != 0:
		return difference{what: "turned", now: c.Rotated}, true
	case c.TracksBefore != nil:
		return difference{what: "tracks", was: len(c.TracksBefore)}, true
	case c.SeriesBefore != nil:
		return difference{what: "titles", was: len(c.SeriesBefore)}, true
	case c.ContentBefore != nil && c.ContentAfter != nil:
		return difference{what: "content", was: c.ContentBefore.Size, now: c.ContentAfter.Size}, true
	}
	return difference{}, false
}

func differences(before, after entitySnapshot) []difference {
	var out []difference
	if before.Title != after.Title {
		out = append(out, difference{"title", before.Title, after.Title})
	}
	var keys []string
	for key := range before.Properties {
		keys = append(keys, key)
	}
	for key := range after.Properties {
		if _, had := before.Properties[key]; !had {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, func(a, b string) int { return cmp.Or(cmp.Compare(saidAt(a), saidAt(b)), cmp.Compare(a, b)) })
	ended := statusOf(before.Properties) != statusOf(after.Properties)
	for _, key := range keys {
		if ended && key == "finished_on" {
			continue
		}
		if was, now := before.Properties[key], after.Properties[key]; key != "completed_at" && !reflect.DeepEqual(was, now) {
			out = append(out, difference{key, was, now})
		}
	}
	if !same(before.ParentID, after.ParentID) {
		out = append(out, difference{"folder", before.ParentID, after.ParentID})
	}
	if !same(before.Body, after.Body) {
		out = append(out, difference{"words", wordsIn(before.Body), wordsIn(after.Body)})
	}
	if before.Locked != after.Locked {
		out = append(out, difference{"locked", before.Locked, after.Locked})
	}
	return out
}

func saidAt(property string) int {
	order := []string{"status", "done", "start_date", "due_date", "start"}
	if i := slices.Index(order, property); i >= 0 {
		return i
	}
	return len(order)
}

func wordsIn(body *string) int {
	if body == nil {
		return 0
	}
	return len(strings.Fields(*body))
}

func sayIn(ctx context.Context, view *store.Queries, list []domain.Activity, found [][]difference) error {
	var ids []uuid.UUID
	for _, changes := range found {
		for _, d := range changes {
			for _, value := range []any{d.was, d.now} {
				if id, ok := idIn(value); ok {
					ids = append(ids, id)
				}
			}
		}
	}
	names, err := view.TitlesOf(ctx, ids)
	if err != nil {
		return err
	}
	inWords := func(value any) string {
		if id, ok := idIn(value); ok {
			return names[id]
		}
		return inWords(value)
	}
	for i, changes := range found {
		for _, d := range changes {
			from, to := inWords(d.was), inWords(d.now)
			if d.was != nil && d.now != nil && from == to && d.what != "words" {
				continue
			}
			list[i].Changed = append(list[i].Changed, domain.ChangedPart{What: d.what, From: from, To: to})
		}
	}
	return nil
}

func idIn(value any) (uuid.UUID, bool) {
	if id, ok := value.(*uuid.UUID); ok {
		if id == nil {
			return uuid.Nil, false
		}
		return *id, true
	}
	text, ok := value.(string)
	if !ok || len(text) != len(uuid.Nil.String()) {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(text)
	return id, err == nil
}

func inWords(value any) string {
	switch v := value.(type) {
	case nil, *uuid.UUID:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		said := make([]string, len(v))
		for i, one := range v {
			said[i] = inWords(one)
		}
		return strings.Join(said, ", ")
	}
	return fmt.Sprint(value)
}
