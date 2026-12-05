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
)

type catalogSeries struct {
	provider string
	id       string
	name     string
	position string
}

var leadingNumber = regexp.MustCompile(`^\d+(\.\d+)?`)

func catalogSeriesOf(md map[string]any) *catalogSeries {
	text := func(key string) string {
		v, _ := md[key].(string)
		return strings.TrimSpace(v)
	}
	if text("series") == "" {
		return nil
	}
	return &catalogSeries{provider: text("provider"), id: text("series_id"), name: text("series"), position: text("series_position")}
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
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	mine := catalogSeriesOf(e.Metadata)
	if mine == nil || !slices.Contains(domain.SeriesKinds, e.Type) {
		return nil, nil
	}
	q := s.store.Q()
	items, err := q.AllOfTypes(ctx, false, e.Type)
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
	all, err := q.AllOfTypes(ctx, false, "series")
	if err != nil {
		return nil, err
	}
	var target *domain.EntitySummary
	var members []domain.Relation
	best := 0
	for i, ser := range all {
		if kind, _ := ser.Properties["kind"].(string); kind != e.Type {
			continue
		}
		rels, err := q.ListRelations(ctx, ser.ID)
		if err != nil {
			return nil, err
		}
		var in []domain.Relation
		score := 0
		for _, r := range rels {
			if r.Type != domain.RelationInSeries || r.SourceID != ser.ID {
				continue
			}
			if r.TargetID == e.ID {
				return nil, nil
			}
			in = append(in, r)
			if _, ok := siblings[r.TargetID]; ok {
				score += 2
			}
		}
		if score == 0 && strings.EqualFold(strings.TrimSpace(ser.Title), mine.name) {
			score = 1
		}
		if score > best {
			best, target, members = score, &all[i], in
		}
	}
	label := mine.position
	if target != nil {
		if hidden, err := s.lockedForAI(ctx, p, target.ID); err != nil || hidden {
			return nil, err
		}
		return s.ChangeSeries(ctx, target.ID, SeriesChange{Add: []SeriesEntryInput{{ID: e.ID, Position: placeBefore(mine, members, siblings), Label: label}}})
	}
	entries := []SeriesEntryInput{{ID: e.ID, Label: label}}
	orders := map[uuid.UUID]*catalogSeries{e.ID: mine}
	for _, it := range free {
		if hidden, err := s.lockedForAI(ctx, p, it.ID); err != nil {
			return nil, err
		} else if hidden {
			continue
		}
		entries = append(entries, SeriesEntryInput{ID: it.ID, Label: siblings[it.ID].position})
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
	ser, err := s.CreateEntity(ctx, CreateEntityInput{Type: "series", Title: mine.name, Properties: map[string]any{"kind": e.Type}})
	if err != nil {
		return nil, err
	}
	return s.ChangeSeries(ctx, ser.ID, SeriesChange{Replace: entries, ReplaceAll: true})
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
