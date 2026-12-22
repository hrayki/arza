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

type SeriesEntry struct {
	ID       uuid.UUID `json:"id"`
	Position *float64  `json:"position,omitempty"`
	Label    string    `json:"label,omitempty"`
}

type SeriesItem struct {
	Item     domain.EntitySummary `json:"item" of:"title"`
	Position float64              `json:"position"`
	Label    string               `json:"label,omitempty"`
}

type SeriesView struct {
	Series   domain.EntitySummary `json:"series" of:"series"`
	Kind     domain.SeriesKind    `json:"kind"`
	Collapse bool                 `json:"collapse"`
	Items    []SeriesItem         `json:"items"`
	Done     int                  `json:"done"`
	Total    int                  `json:"total"`
}

type ItemSeriesContext struct {
	Series domain.EntitySummary `json:"series" of:"series"`
	Kind   domain.SeriesKind    `json:"kind"`
	Index  int                  `json:"index"`
	Total  int                  `json:"total"`
	Done   int                  `json:"done"`
	Label  string               `json:"label,omitempty"`
	Prev   *SeriesItem          `json:"prev,omitempty"`
	Next   *SeriesItem          `json:"next,omitempty"`
	Items  []SeriesItem         `json:"items"`
}

func summaryFromEntity(e *domain.Entity) domain.EntitySummary {
	return domain.EntitySummary{
		ID: e.ID, Type: e.Type, Title: e.Title, ParentID: e.ParentID,
		Properties: e.Properties, Metadata: e.Metadata, Locked: e.Locked,
		Version: e.Version, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

func (s *Service) ListSeries(ctx context.Context, kind domain.SeriesKind) ([]SeriesView, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	if kind != "" && !slices.Contains(kind.Values(), string(kind)) {
		return nil, domain.Invalid("kind", "unsupported series kind %q", kind)
	}
	list, err := view.ListEntities(ctx, domain.ListFilter{Types: []domain.Type{domain.TypeSeries}, Limit: 500})
	if err != nil {
		return nil, err
	}
	rels, err := view.ListRelationsByType(ctx, domain.RelationInSeries)
	if err != nil {
		return nil, err
	}
	bySeries := make(map[uuid.UUID][]domain.Relation)
	for _, r := range rels {
		bySeries[r.SourceID] = append(bySeries[r.SourceID], r)
	}
	live, err := membersOf(ctx, view, rels)
	if err != nil {
		return nil, err
	}

	out := make([]SeriesView, 0, len(list))
	for _, ser := range list {
		if of := viewSeries(ser, live, bySeries[ser.ID]); kind == "" || of.Kind == kind {
			out = append(out, of)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Series.Title) < strings.ToLower(out[j].Series.Title)
	})
	return out, nil
}

func (s *Service) GetSeries(ctx context.Context, id uuid.UUID) (*SeriesView, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	e, err := view.GetEntity(ctx, id, false)
	if err != nil {
		return nil, err
	}
	if e.Type != domain.TypeSeries {
		return nil, domain.Invalid("id", "not a series")
	}
	rels, err := view.ListRelations(ctx, id)
	if err != nil {
		return nil, err
	}
	rels = slices.DeleteFunc(rels, func(r domain.Relation) bool { return r.Type != domain.RelationInSeries || r.SourceID != id })
	live, err := membersOf(ctx, view, rels)
	if err != nil {
		return nil, err
	}
	of := viewSeries(summaryFromEntity(e), live, rels)
	return &of, nil
}

func (s *Service) SetSeriesItems(ctx context.Context, seriesID uuid.UUID, entries []SeriesEntry) (*SeriesView, error) {
	if _, err := s.ChangeSeries(ctx, seriesID, SeriesChange{Replace: entries, ReplaceAll: true}); err != nil {
		return nil, err
	}
	return s.GetSeries(ctx, seriesID)
}

func (s *Service) EntitySeries(ctx context.Context, itemID uuid.UUID) ([]ItemSeriesContext, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	rels, err := view.ListRelations(ctx, itemID)
	if err != nil {
		return nil, err
	}
	out := make([]ItemSeriesContext, 0)
	for _, r := range rels {
		if r.Type != domain.RelationInSeries || r.TargetID != itemID {
			continue
		}
		detail, err := s.GetSeries(ctx, r.SourceID)
		if errors.Is(err, domain.ErrNotFound) {
			continue
		} else if err != nil {
			return nil, err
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
			Series: detail.Series,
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

func membersOf(ctx context.Context, view *store.Queries, rels []domain.Relation) (map[uuid.UUID]domain.EntitySummary, error) {
	ids := make([]uuid.UUID, 0, len(rels))
	for _, r := range rels {
		ids = append(ids, r.TargetID)
	}
	return view.SummariesOf(ctx, ids)
}

func viewSeries(series domain.EntitySummary, live map[uuid.UUID]domain.EntitySummary, rels []domain.Relation) SeriesView {
	about := domain.Read[domain.SeriesProperties](series.Properties)
	of := SeriesView{Series: series, Kind: about.Kind, Collapse: about.Collapse, Items: make([]SeriesItem, 0, len(rels))}
	for i, r := range rels {
		e, ok := live[r.TargetID]
		if !ok {
			continue
		}
		pos := float64(i + 1)
		if r.Position != nil {
			pos = *r.Position
		}
		if statusOf(e.Properties) == domain.StatusDone {
			of.Done++
		}
		of.Items = append(of.Items, SeriesItem{Item: e, Position: pos, Label: r.Label})
	}
	of.Total = len(of.Items)
	return of
}
