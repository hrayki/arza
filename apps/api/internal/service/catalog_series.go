package service

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type catalogSeries struct {
	provider string
	id       string
	name     string
	position string
}

var leadingNumber = regexp.MustCompile(`^\d+(\.\d+)?`)

func catalogSeriesOf(md map[string]any) *catalogSeries {
	t := domain.Read[domain.TitleMetadata](md)
	if strings.TrimSpace(t.Series) == "" {
		return nil
	}
	return &catalogSeries{
		provider: t.Provider, id: strings.TrimSpace(t.SeriesID), name: strings.TrimSpace(t.Series), position: strings.TrimSpace(t.SeriesPosition),
	}
}

func (c *catalogSeries) sameAs(o *catalogSeries) bool {
	if c == nil || o == nil || c.provider != o.provider {
		return false
	}
	if c.id != "" || o.id != "" {
		return c.id == o.id
	}
	return strings.EqualFold(c.name, o.name)
}

func (c *catalogSeries) order() (float64, bool) {
	m := leadingNumber.FindString(c.position)
	if m == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(m, 64)
	return n, err == nil
}

func (s *Service) fileUnderCatalogSeries(ctx context.Context, e *domain.Entity) (*SeriesChangeResult, error) {
	mine := catalogSeriesOf(e.Metadata)
	if mine == nil || !slices.Contains(domain.SeriesKind("").Values(), string(e.Type)) {
		return nil, nil
	}
	var res *SeriesChangeResult
	if err := s.library.Change(ctx, func(tx *store.Tx) (err error) {
		res, err = fileUnderSeries(ctx, tx, e, mine)
		return err
	}); err != nil || res == nil {
		return nil, err
	}
	s.publish(domain.TypeSeries, res.ID, nil, live.Updated)
	return res, nil
}

func fileUnderSeries(ctx context.Context, tx *store.Tx, e *domain.Entity, mine *catalogSeries) (*SeriesChangeResult, error) {
	items, err := tx.AllOfTypes(ctx, e.Type)
	if err != nil {
		return nil, err
	}
	siblings := map[uuid.UUID]*catalogSeries{}
	var free []domain.EntitySummary
	for _, it := range items {
		if c := catalogSeriesOf(it.Metadata); it.ID != e.ID && mine.sameAs(c) {
			siblings[it.ID] = c
			free = append(free, it)
		}
	}
	existing, err := tx.AllOfTypes(ctx, domain.TypeSeries)
	if err != nil {
		return nil, err
	}
	rels, err := tx.ListRelationsByType(ctx, domain.RelationInSeries)
	if err != nil {
		return nil, err
	}
	membersOf := map[uuid.UUID][]domain.Relation{}
	for _, r := range rels {
		membersOf[r.SourceID] = append(membersOf[r.SourceID], r)
	}
	var target *domain.EntitySummary
	var members []domain.Relation
	best := 0
	for i, ser := range existing {
		if kind := domain.Read[domain.SeriesProperties](ser.Properties).Kind; string(kind) != string(e.Type) {
			continue
		}
		in, score := membersOf[ser.ID], 0
		for _, r := range in {
			if r.TargetID == e.ID {
				return nil, nil
			}
			if _, ok := siblings[r.TargetID]; ok {
				score += 2
			}
		}
		if score == 0 && strings.EqualFold(strings.TrimSpace(ser.Title), mine.name) {
			score = 1
		}
		if score > best {
			best, target, members = score, &existing[i], in
		}
	}
	label := mine.position
	if target != nil {
		return changeSeries(ctx, tx, target.ID, SeriesChange{Add: []SeriesEntry{{ID: e.ID, Position: placeBefore(mine, members, siblings), Label: label}}})
	}
	entries := []SeriesEntry{{ID: e.ID, Label: label}}
	orders := map[uuid.UUID]*catalogSeries{e.ID: mine}
	for _, it := range free {
		entries = append(entries, SeriesEntry{ID: it.ID, Label: siblings[it.ID].position})
		orders[it.ID] = siblings[it.ID]
	}
	if len(entries) < 2 {
		return nil, nil
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, aok := orders[entries[i].ID].order()
		b, bok := orders[entries[j].ID].order()
		if aok != bok {
			return aok
		}
		return aok && a < b
	})
	ser, err := createEntity(ctx, tx, CreateEntityInput{
		Type: domain.TypeSeries, Title: mine.name, Properties: domain.Fields(domain.SeriesProperties{Kind: domain.SeriesKind(e.Type)}),
	})
	if err != nil {
		return nil, err
	}
	return changeSeries(ctx, tx, ser.ID, SeriesChange{Replace: entries, ReplaceAll: true})
}

func placeBefore(mine *catalogSeries, members []domain.Relation, siblings map[uuid.UUID]*catalogSeries) *float64 {
	order, ok := mine.order()
	if !ok {
		return nil
	}
	sorted := slices.Clone(members)
	pos := func(r domain.Relation) float64 {
		if r.Position == nil {
			return 0
		}
		return *r.Position
	}
	sort.SliceStable(sorted, func(i, j int) bool { return pos(sorted[i]) < pos(sorted[j]) })
	for _, r := range sorted {
		c, known := siblings[r.TargetID]
		if !known {
			continue
		}
		if o, ok := c.order(); ok && o > order {
			at := pos(r)
			return &at
		}
	}
	return nil
}
