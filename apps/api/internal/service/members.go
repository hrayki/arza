package service

import (
	"context"
	"errors"
	"sort"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type slot struct {
	id     uuid.UUID
	title  string
	pos    float64
	label  string
	hidden bool
	locked bool
}

func hiddenOrTrashed(m store.Member) bool { return m.Hidden || m.Trashed }

func listSlots(ctx context.Context, tx *store.Tx, listID uuid.UUID, relType domain.RelationType, hidden func(store.Member) bool) ([]slot, error) {
	list, err := tx.Members(ctx, listID, relType)
	if err != nil {
		return nil, err
	}
	out := make([]slot, 0, len(list))
	for _, m := range list {
		out = append(out, slot{id: m.ID, title: m.Title, pos: m.Position, label: m.Label, hidden: hidden(m), locked: m.Hidden})
	}
	return out, nil
}

func storeSlots(ctx context.Context, tx *store.Tx, listID uuid.UUID, relType domain.RelationType, slots []slot) error {
	list := make([]store.Member, 0, len(slots))
	for _, sl := range slots {
		list = append(list, store.Member{ID: sl.id, Position: sl.pos, Label: sl.label})
	}
	return tx.ReplaceMembers(ctx, listID, relType, list)
}

func arrange(old, chosen []slot, explicit bool) []slot {
	sort.SliceStable(chosen, func(i, j int) bool { return chosen[i].pos < chosen[j].pos })
	final := append([]slot{}, chosen...)
	for i, m := range old {
		if !m.hidden {
			continue
		}
		at := min(i, len(final))
		final = append(final[:at], append([]slot{m}, final[at:]...)...)
	}
	if len(chosen) == 0 {
		return final
	}
	if !explicit {
		n := 0
		for i := range final {
			if !final[i].locked {
				n++
				final[i].pos = float64(n)
			}
		}
	}
	between := func(sl slot) bool { return sl.locked || (explicit && sl.hidden) }
	for i := 0; i < len(final); {
		if !between(final[i]) {
			i++
			continue
		}
		j := i
		for j < len(final) && between(final[j]) {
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
	return final
}

type memberList struct {
	relation domain.RelationType
	explicit bool
	record   func(changes *domain.Changes, before []domain.MemberBefore)
}

var (
	tracksOf = memberList{relation: domain.RelationInPlaylist, record: func(c *domain.Changes, before []domain.MemberBefore) { c.TracksBefore = before }}
	titlesOf = memberList{relation: domain.RelationInSeries, record: func(c *domain.Changes, before []domain.MemberBefore) { c.SeriesBefore = before }, explicit: true}
)

func changeMembers(ctx context.Context, tx *store.Tx, e *domain.Entity, l memberList, change func(old []slot) ([]slot, error)) error {
	old, err := listSlots(ctx, tx, e.ID, l.relation, hiddenOrTrashed)
	if err != nil {
		return err
	}
	before := make([]domain.MemberBefore, len(old))
	for i, sl := range old {
		before[i] = domain.MemberBefore{ID: sl.id, Position: &sl.pos, Label: sl.label}
	}
	changes := subject(e)
	l.record(&changes, before)
	next, err := change(old)
	if err != nil {
		return err
	}
	if err := storeSlots(ctx, tx, e.ID, l.relation, next); err != nil {
		return err
	}
	return tx.Record(ctx, &e.ID, domain.ActionUpdated, changes)
}

func undoMembers(ctx context.Context, tx *store.Tx, e *domain.Entity, l memberList, before []slot) error {
	back := map[uuid.UUID]bool{}
	var chosen []slot
	for _, sl := range before {
		if _, err := tx.GetEntity(ctx, sl.id, true); errors.Is(err, domain.ErrNotFound) {
			continue
		} else if err != nil {
			return err
		}
		back[sl.id] = true
		chosen = append(chosen, sl)
	}
	return changeMembers(ctx, tx, e, l, func([]slot) ([]slot, error) {
		old, err := listSlots(ctx, tx, e.ID, l.relation, func(m store.Member) bool {
			return m.Hidden || (m.Trashed && !back[m.ID])
		})
		return arrange(old, chosen, l.explicit), err
	})
}
