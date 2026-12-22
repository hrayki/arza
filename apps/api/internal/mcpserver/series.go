package mcpserver

import (
	"context"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSeries(s *mcp.Server, svc *service.Service) {
	addByID(s, svc, &mcp.Tool{
		Name:        "view_series",
		Description: "List a media series' entries in order with their positions and labels, and show them to the user to reorder where the client can.",
		Annotations: reads,
		Meta:        showsUI(seriesURI),
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		return seriesMembers(ctx, svc, id, false)
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "series_members",
		Description: "Read a series' members in order, with small covers, for the series order view.",
		Annotations: reads,
		Meta:        mcp.Meta{"ui": map[string]any{"resourceUri": seriesURI, "visibility": []string{"app"}}},
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		return seriesMembers(ctx, svc, id, true)
	})

	type seriesEntryIn struct {
		ID       string   `json:"id" jsonschema:"Item UUID matching the series kind"`
		Position *float64 `json:"position,omitempty" jsonschema:"Optional sort position (defaults to 1-based list order)"`
		Label    string   `json:"label,omitempty" jsonschema:"Optional volume label (e.g. Book 1, Vol. 2, Part 3)"`
	}
	type seriesAddIn struct {
		ID       string   `json:"id"`
		Position *float64 `json:"position,omitempty"`
		Label    string   `json:"label,omitempty"`
	}
	type seriesMoveIn struct {
		ID       string   `json:"id"`
		Position *float64 `json:"position,omitempty"`
		Label    *string  `json:"label,omitempty" jsonschema:"Empty to clear"`
	}
	type setSeriesIn struct {
		ID     string          `json:"id" jsonschema:"Series UUID"`
		Items  []seriesEntryIn `json:"items,omitempty" jsonschema:"Ordered entries replacing the whole series"`
		Add    []seriesAddIn   `json:"add,omitempty" jsonschema:"Entries to add, at the end unless a position is given"`
		Move   []seriesMoveIn  `json:"move,omitempty" jsonschema:"Members to give a new position or label"`
		Remove []string        `json:"remove,omitempty" jsonschema:"Member UUIDs to take out"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "set_series",
		Description: "Change the ordered entries and optional volume labels of a media series: replace them all with items, or add, move and remove some (every entry must match the series kind).",
		Annotations: rewrites,
	}, func(ctx context.Context, in setSeriesIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		edits := len(in.Add) + len(in.Move) + len(in.Remove)
		switch {
		case in.Items == nil && edits == 0:
			return nil, domain.Invalid("items", "say what to change with items, or with add, move and remove")
		case in.Items != nil && edits > 0:
			return nil, domain.Invalid("items", "give either items or add, move and remove, not both")
		}
		ch := service.SeriesChange{ReplaceAll: in.Items != nil}
		for _, it := range in.Items {
			member, err := domain.ParseID("items.id", it.ID)
			if err != nil {
				return nil, err
			}
			ch.Replace = append(ch.Replace, service.SeriesEntryInput{ID: member, Position: it.Position, Label: it.Label})
		}
		for _, it := range in.Add {
			member, err := domain.ParseID("add.id", it.ID)
			if err != nil {
				return nil, err
			}
			ch.Add = append(ch.Add, service.SeriesEntryInput{ID: member, Position: it.Position, Label: it.Label})
		}
		for _, it := range in.Move {
			member, err := domain.ParseID("move.id", it.ID)
			if err != nil {
				return nil, err
			}
			ch.Move = append(ch.Move, service.SeriesMove{ID: member, Position: it.Position, Label: it.Label})
		}
		if ch.Remove, err = domain.ParseIDs("remove", in.Remove); err != nil {
			return nil, err
		}
		return svc.ChangeSeries(ctx, id, ch)
	})
}

type seriesMember struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Year     int       `json:"year,omitempty"`
	By       string    `json:"by,omitempty"`
	Status   string    `json:"status,omitempty"`
	Label    string    `json:"label,omitempty"`
	Position float64   `json:"position"`
	Cover    string    `json:"cover,omitempty"`
}

type seriesView struct {
	ID      uuid.UUID      `json:"id"`
	Title   string         `json:"title"`
	Kind    string         `json:"kind"`
	CanEdit bool           `json:"can_edit"`
	Members []seriesMember `json:"members"`
}

func seriesMembers(ctx context.Context, svc *service.Service, id uuid.UUID, covers bool) (*seriesView, error) {
	d, err := svc.GetSeries(ctx, id)
	if err != nil {
		return nil, err
	}
	p, _ := domain.PrincipalFrom(ctx)
	items := make([]domain.EntitySummary, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, it.Item)
	}
	rows, err := svc.Rows(ctx, items)
	if err != nil {
		return nil, err
	}
	out := &seriesView{ID: d.Series.ID, Title: d.Series.Title, Kind: d.Kind, CanEdit: p.CanWrite, Members: make([]seriesMember, 0, len(d.Items))}
	for i, it := range d.Items {
		m := seriesMember{
			ID: it.Item.ID, Title: it.Item.Title, Year: rows[i].Year, By: rows[i].By, Status: rows[i].Status,
			Label: it.Label, Position: it.Position,
		}
		if covers {
			m.Cover = coverOf(ctx, svc, it.Item.Metadata)
		}
		out.Members = append(out.Members, m)
	}
	return out, nil
}
