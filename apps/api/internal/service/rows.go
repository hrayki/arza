package service

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

type RowSeries struct {
	Title    string  `json:"title"`
	Position float64 `json:"position"`
	Label    string  `json:"label,omitempty"`
}

type ItemRow struct {
	ID      uuid.UUID       `json:"id"`
	Type    domain.Type     `json:"type"`
	Title   string          `json:"title"`
	Status  domain.Status   `json:"status,omitempty"`
	By      string          `json:"by,omitempty"`
	Year    int             `json:"year,omitempty"`
	Kind    domain.FileKind `json:"kind,omitempty"`
	Props   map[string]any  `json:"props,omitempty"`
	Series  []RowSeries     `json:"series,omitempty"`
	Parent  string          `json:"parent,omitempty"`
	Snippet string          `json:"snippet,omitempty"`
}

func (s *Service) Rows(ctx context.Context, items []domain.EntitySummary) ([]ItemRow, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(items))
	var parents []uuid.UUID
	for _, it := range items {
		ids = append(ids, it.ID)
		if it.ParentID != nil {
			parents = append(parents, *it.ParentID)
		}
	}
	series, err := view.SeriesOf(ctx, ids)
	if err != nil {
		return nil, err
	}
	titles, err := view.TitlesOf(ctx, parents)
	if err != nil {
		return nil, err
	}
	out := make([]ItemRow, 0, len(items))
	for _, it := range items {
		row := ItemRow{ID: it.ID, Type: it.Type, Title: it.Title}
		row.Status, row.By, row.Year = statusOf(it.Properties), byline(it), domain.Read[domain.TitleMetadata](it.Metadata).Year
		if it.Type == domain.TypeFile {
			row.Kind = fileOf(it.Metadata).Kind
		}
		for k, v := range it.Properties {
			if k == "status" && row.Status != "" {
				continue
			}
			switch val := v.(type) {
			case bool, float64:
			case string:
				if val == "" || len(val) > 120 {
					continue
				}
			default:
				continue
			}
			if row.Props == nil {
				row.Props = map[string]any{}
			}
			row.Props[k] = v
		}
		for _, m := range series[it.ID] {
			rs := RowSeries{Title: m.Title, Position: m.Position}
			if m.Label != formatPosition(m.Position) {
				rs.Label = m.Label
			}
			row.Series = append(row.Series, rs)
		}
		if it.ParentID != nil {
			row.Parent = titles[*it.ParentID]
		}
		if strings.Contains(it.Snippet, "⟦") {
			row.Snippet = BracketMatches(it.Snippet)
		}
		out = append(out, row)
	}
	return out, nil
}

var bracketed = strings.NewReplacer("⟦", "[", "⟧", "]")

func BracketMatches(snippet string) string { return bracketed.Replace(snippet) }

func byline(it domain.EntitySummary) string {
	names := domain.Read[domain.TitleMetadata](it.Metadata).Authors
	switch {
	case it.Type == domain.TypeShow:
		return domain.Read[domain.ShowMetadata](it.Metadata).Network
	case it.Type == domain.TypeGame && len(names) == 0:
		names = domain.Read[domain.GameMetadata](it.Metadata).Developers
	}
	if len(names) > 3 {
		names = append(slices.Clone(names[:3]), "et al.")
	}
	return strings.Join(names, ", ")
}
