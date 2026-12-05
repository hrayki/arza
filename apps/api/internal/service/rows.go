package service

import (
	"context"
	"regexp"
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
	ID      uuid.UUID      `json:"id"`
	Type    string         `json:"type"`
	Title   string         `json:"title"`
	Status  string         `json:"status,omitempty"`
	By      string         `json:"by,omitempty"`
	Year    int            `json:"year,omitempty"`
	Kind    string         `json:"kind,omitempty"`
	Props   map[string]any `json:"props,omitempty"`
	Series  []RowSeries    `json:"series,omitempty"`
	Parent  string         `json:"parent,omitempty"`
	Snippet string         `json:"snippet,omitempty"`
}

func (s *Service) Rows(ctx context.Context, items []domain.EntitySummary) ([]ItemRow, error) {
	p, err := principal(ctx)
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
	series, err := s.store.Q().SeriesOf(ctx, ids, p.IsAI())
	if err != nil {
		return nil, err
	}
	titles, err := s.store.Q().TitlesOf(ctx, parents)
	if err != nil {
		return nil, err
	}
	out := make([]ItemRow, 0, len(items))
	for _, it := range items {
		row := ItemRow{ID: it.ID, Type: it.Type, Title: it.Title}
		row.Status, _ = it.Properties["status"].(string)
		row.By = byline(it.Metadata)
		if y, ok := it.Metadata["year"].(float64); ok && y > 0 {
			row.Year = int(y)
		}
		if it.Type == "file" {
			row.Kind, _ = it.Metadata["kind"].(string)
		}
		for k, v := range it.Properties {
			if k == "status" {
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
		if snippetMark.MatchString(it.Snippet) {
			row.Snippet = it.Snippet
		}
		out = append(out, row)
	}
	return out, nil
}

var snippetMark = regexp.MustCompile(`\[[^\]]+\]([^(]|$)`)

func byline(md map[string]any) string {
	for _, key := range []string{"authors", "developers", "directors"} {
		raw, _ := md[key].([]any)
		var names []string
		for _, v := range raw {
			if n, ok := v.(string); ok && strings.TrimSpace(n) != "" {
				names = append(names, strings.TrimSpace(n))
			}
		}
		if len(names) > 3 {
			names = append(names[:3], "et al.")
		}
		if len(names) > 0 {
			return strings.Join(names, ", ")
		}
	}
	network, _ := md["network"].(string)
	return network
}
