package service

import (
	"context"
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
	if _, err := s.ChangeSeries(ctx, seriesID, SeriesChange{Replace: entries, ReplaceAll: true}); err != nil {
		return nil, err
	}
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
