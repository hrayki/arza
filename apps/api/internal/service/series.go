package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type SeriesEntryInput struct {
	ID       uuid.UUID
	Position *float64
	Label    string
}

type SeriesItem struct {
	Item     domain.EntitySummary `json:"item"`
	Position float64              `json:"position"`
	Label    string               `json:"label,omitempty"`
}

type SeriesView struct {
	Series   domain.EntitySummary `json:"series"`
	Kind     string               `json:"kind"`
	Collapse bool                 `json:"collapse"`
	Items    []SeriesItem         `json:"items"`
	Done     int                  `json:"done"`
	Total    int                  `json:"total"`
}

type SeriesDetail struct {
	Series   *domain.Entity `json:"series"`
	Kind     string         `json:"kind"`
	Collapse bool           `json:"collapse"`
	Items    []SeriesItem   `json:"items"`
	Done     int            `json:"done"`
	Total    int            `json:"total"`
}

type ItemSeriesContext struct {
	Series domain.EntitySummary `json:"series"`
	Kind   string               `json:"kind"`
	Index  int                  `json:"index"`
	Total  int                  `json:"total"`
	Done   int                  `json:"done"`
	Label  string               `json:"label,omitempty"`
	Prev   *SeriesItem          `json:"prev,omitempty"`
	Next   *SeriesItem          `json:"next,omitempty"`
	Items  []SeriesItem         `json:"items"`
}

func summaryFromEntity(e *domain.Entity) domain.EntitySummary {
	builtin, _ := e.Metadata["builtin"].(string)
	return domain.EntitySummary{
		ID: e.ID, Type: e.Type, Title: e.Title, ParentID: e.ParentID,
		Properties: e.Properties, Metadata: e.Metadata, Locked: e.Locked,
		Builtin: builtin, UpdatedAt: e.UpdatedAt,
	}
}

func (s *Service) ListSeries(ctx context.Context, kind string) ([]SeriesView, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if kind != "" && !slices.Contains(domain.SeriesKinds, kind) {
		return nil, domain.Invalid("kind", "unsupported series kind %q", kind)
	}
	list, err := s.ListEntities(ctx, store.ListFilter{Types: []string{"series"}, Limit: 500})
	if err != nil {
		return nil, err
	}
	rels, err := s.store.Q().ListRelationsByType(ctx, domain.RelationInSeries)
	if err != nil {
		return nil, err
	}
	bySeries := make(map[uuid.UUID][]domain.Relation)
	for _, r := range rels {
		bySeries[r.SourceID] = append(bySeries[r.SourceID], r)
	}

	out := make([]SeriesView, 0, len(list))
	for _, ser := range list {
		sk, _ := ser.Properties["kind"].(string)
		if kind != "" && sk != kind {
			continue
		}
		collapse, _ := ser.Properties["collapse"].(bool)
		items, done := s.resolveSeriesItems(ctx, p, bySeries[ser.ID])
		out = append(out, SeriesView{
			Series:   ser,
			Kind:     sk,
			Collapse: collapse,
			Items:    items,
			Done:     done,
			Total:    len(items),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Series.Title) < strings.ToLower(out[j].Series.Title)
	})
	return out, nil
}

func (s *Service) GetSeries(ctx context.Context, id uuid.UUID) (*SeriesDetail, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	e, err := s.GetEntity(ctx, id)
	if err != nil {
		return nil, err
	}
	if e.Type != "series" {
		return nil, domain.ErrNotFound
	}
	rels, err := s.store.Q().ListRelations(ctx, id)
	if err != nil {
		return nil, err
	}
	outgoing := make([]domain.Relation, 0, len(rels))
	for _, r := range rels {
		if r.Type == domain.RelationInSeries && r.SourceID == id {
			outgoing = append(outgoing, r)
		}
	}
	items, done := s.resolveSeriesItems(ctx, p, outgoing)
	sk, _ := e.Properties["kind"].(string)
	collapse, _ := e.Properties["collapse"].(bool)
	return &SeriesDetail{
		Series:   e,
		Kind:     sk,
		Collapse: collapse,
		Items:    items,
		Done:     done,
		Total:    len(items),
	}, nil
}

func (s *Service) SetSeriesItems(ctx context.Context, seriesID uuid.UUID, entries []SeriesEntryInput) (*SeriesDetail, error) {
	p, err := writer(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &seriesID); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		id := entry.ID
		if err := s.checkLockedForAI(ctx, p, &id); err != nil {
			return nil, err
		}
	}
	err = s.store.InTx(ctx, func(q *store.Queries) error {
		ser, err := q.GetEntity(ctx, seriesID, false)
		if err != nil || ser.Type != "series" {
			return domain.ErrNotFound
		}
		sk, _ := ser.Properties["kind"].(string)
		seen := make(map[uuid.UUID]bool, len(entries))
		targets := make([]store.LabeledTarget, 0, len(entries))
		for i, entry := range entries {
			if seen[entry.ID] {
				continue
			}
			item, err := q.GetEntity(ctx, entry.ID, false)
			if errors.Is(err, domain.ErrNotFound) {
				return domain.Invalid("items", "item %s not found", entry.ID)
			} else if err != nil {
				return err
			}
			if item.Type != sk {
				return domain.Invalid("items", "%q is a %s, expected %s", item.Title, item.Type, sk)
			}
			pos := float64(i + 1)
			if entry.Position != nil {
				pos = *entry.Position
			}
			seen[entry.ID] = true
			targets = append(targets, store.LabeledTarget{
				TargetID: entry.ID,
				Position: pos,
				Label:    strings.TrimSpace(entry.Label),
			})
		}

		rels, err := q.ListRelations(ctx, seriesID)
		if err != nil {
			return err
		}
		before := make([]map[string]any, 0)
		for _, r := range rels {
			if r.Type == domain.RelationInSeries && r.SourceID == seriesID {
				pos := 0.0
				if r.Position != nil {
					pos = *r.Position
				}
				before = append(before, map[string]any{
					"id":       r.TargetID.String(),
					"position": pos,
					"label":    r.Label,
				})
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
	return s.GetSeries(ctx, seriesID)
}

func (s *Service) EntitySeries(ctx context.Context, itemID uuid.UUID) ([]ItemSeriesContext, error) {
	p, err := principal(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.checkLockedForAI(ctx, p, &itemID); err != nil {
		return nil, err
	}
	rels, err := s.store.Q().ListRelations(ctx, itemID)
	if err != nil {
		return nil, err
	}
	out := make([]ItemSeriesContext, 0)
	for _, r := range rels {
		if r.Type != domain.RelationInSeries || r.TargetID != itemID {
			continue
		}
		if hidden, err := s.lockedForAI(ctx, p, r.SourceID); err != nil || hidden {
			continue
		}
		detail, err := s.GetSeries(ctx, r.SourceID)
		if err != nil {
			continue
		}
		idx := -1
		lbl := ""
		for i, it := range detail.Items {
			if it.Item.ID == itemID {
				idx = i
				lbl = it.Label
				break
			}
		}
		if idx < 0 {
			continue
		}
		entry := ItemSeriesContext{
			Series: summaryFromEntity(detail.Series),
			Kind:   detail.Kind,
			Index:  idx,
			Total:  detail.Total,
			Done:   detail.Done,
			Label:  lbl,
			Items:  detail.Items,
		}
		if idx > 0 {
			prev := detail.Items[idx-1]
			entry.Prev = &prev
		}
		if idx+1 < len(detail.Items) {
			next := detail.Items[idx+1]
			entry.Next = &next
		}
		out = append(out, entry)
	}
	return out, nil
}

func (s *Service) resolveSeriesItems(ctx context.Context, p domain.Principal, rels []domain.Relation) ([]SeriesItem, int) {
	sorted := slices.Clone(rels)
	sort.SliceStable(sorted, func(i, j int) bool {
		pi, pj := 0.0, 0.0
		if sorted[i].Position != nil {
			pi = *sorted[i].Position
		}
		if sorted[j].Position != nil {
			pj = *sorted[j].Position
		}
		return pi < pj
	})
	items := make([]SeriesItem, 0, len(sorted))
	done := 0
	for i, r := range sorted {
		if hidden, err := s.lockedForAI(ctx, p, r.TargetID); err != nil || hidden {
			continue
		}
		e, err := s.store.Q().GetEntity(ctx, r.TargetID, false)
		if err != nil {
			continue
		}
		pos := float64(i + 1)
		if r.Position != nil {
			pos = *r.Position
		}
		if st, _ := e.Properties["status"].(string); st == "done" {
			done++
		}
		items = append(items, SeriesItem{
			Item:     summaryFromEntity(e),
			Position: pos,
			Label:    r.Label,
		})
	}
	return items, done
}
