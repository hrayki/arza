package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSeries(s *mcp.Server, svc *service.Service) {
	type viewSeriesIn struct {
		ID     string `json:"id"`
		Offset int    `json:"offset,omitempty" jsonschema:"Entries to skip"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "view_series",
		Description: "List a series' entries in order, with positions and labels, and show them to the user to reorder where the chat can.",
		Annotations: reads,
		Meta:        showsUI(seriesURI),
	}, func(ctx context.Context, in viewSeriesIn) (any, error) {
		return seriesPage(ctx, svc, in.ID, in.Offset, false)
	})

	add(s, svc, &mcp.Tool{
		Name:        "series_members",
		Description: "Read a series' members in order, with small covers, for the series order view.",
		Annotations: reads,
		Meta:        mcp.Meta{"ui": map[string]any{"resourceUri": seriesURI, "visibility": []string{"app"}}},
	}, func(ctx context.Context, in viewSeriesIn) (any, error) {
		return seriesPage(ctx, svc, in.ID, in.Offset, true)
	})

	type seriesEntryIn struct {
		ID       string   `json:"id"`
		Position *float64 `json:"position,omitempty" jsonschema:"Default: its place in the list"`
		Label    string   `json:"label,omitempty" jsonschema:"e.g. Book 1 or Vol. 2"`
	}
	type seriesAddIn struct {
		ID       string   `json:"id"`
		Position *float64 `json:"position,omitempty"`
		Label    string   `json:"label,omitempty"`
	}
	type seriesMoveIn struct {
		ID       string   `json:"id"`
		Position *float64 `json:"position,omitempty"`
		Label    *string  `json:"label,omitempty" jsonschema:"Empty clears it"`
	}
	type setSeriesIn struct {
		ID     string          `json:"id" jsonschema:"Series UUID"`
		Items  []seriesEntryIn `json:"items,omitempty" jsonschema:"The whole series in order; entries left out are removed"`
		Add    []seriesAddIn   `json:"add,omitempty" jsonschema:"Put at the end unless position is given"`
		Move   []seriesMoveIn  `json:"move,omitempty" jsonschema:"Members to give a new position or label"`
		Remove []string        `json:"remove,omitempty" jsonschema:"Member UUIDs"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "set_series",
		Description: "Change the entries of a series: replace them all with items, or add, move and remove some. Every entry must be of the series' kind.",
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
			ch.Replace = append(ch.Replace, service.SeriesEntry{ID: member, Position: it.Position, Label: it.Label})
		}
		for _, it := range in.Add {
			member, err := domain.ParseID("add.id", it.ID)
			if err != nil {
				return nil, err
			}
			ch.Add = append(ch.Add, service.SeriesEntry{ID: member, Position: it.Position, Label: it.Label})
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
		if n := max(len(ch.Replace), len(ch.Add)+len(ch.Move)+len(ch.Remove)); n > maxEntries {
			return nil, domain.Invalid("items", "at most %d entries at once, and this has %d; nothing was changed", maxEntries, n)
		}
		res, err := svc.ChangeSeries(ctx, id, ch)
		if err != nil {
			return nil, err
		}
		return seriesChanged(res)
	})
}

type seriesMember struct {
	ID       uuid.UUID     `json:"id"`
	Title    string        `json:"title"`
	Year     int           `json:"year,omitempty"`
	By       string        `json:"by,omitempty"`
	Status   domain.Status `json:"status,omitempty"`
	Label    string        `json:"label,omitempty"`
	Position float64       `json:"position"`
	Cover    string        `json:"cover,omitempty"`
}

type seriesView struct {
	ID         uuid.UUID         `json:"id"`
	Title      string            `json:"title"`
	Kind       domain.SeriesKind `json:"kind"`
	CanEdit    bool              `json:"can_edit"`
	Total      int               `json:"total"`
	Members    []json.RawMessage `json:"members"`
	NextOffset int               `json:"next_offset,omitempty"`
	Note       string            `json:"note,omitempty"`
}

const maxEntries = 1000

func seriesPage(ctx context.Context, svc *service.Service, rawID string, offset int, covers bool) (*seriesView, error) {
	id, err := domain.ParseID("id", rawID)
	if err != nil {
		return nil, err
	}
	if offset, _, err = window(offset, 0, 0, 0); err != nil {
		return nil, err
	}
	d, err := svc.GetSeries(ctx, id)
	if err != nil {
		return nil, err
	}
	p, _ := domain.PrincipalFrom(ctx)
	page, room := after(d.Items, offset), maxAnswer-envelope
	if covers {
		room = maxForView - envelope
	}
	items := make([]domain.EntitySummary, 0, len(page))
	for _, it := range page {
		items = append(items, it.Item)
	}
	rows, err := svc.Rows(ctx, items)
	if err != nil {
		return nil, err
	}
	out := &seriesView{ID: d.Series.ID, Title: clip(d.Series.Title, 200), Kind: d.Kind, CanEdit: p.CanWrite, Total: d.Total, Members: []json.RawMessage{}}
	for i, it := range page {
		m := seriesMember{
			ID: it.Item.ID, Title: clip(it.Item.Title, 200), Year: rows[i].Year, By: clip(rows[i].By, 100), Status: rows[i].Status,
			Label: clip(it.Label, 100), Position: it.Position,
		}
		if covers {
			m.Cover = coverOf(ctx, svc, it.Item.Metadata)
		}
		raw, err := compact(m)
		if err != nil {
			return nil, err
		}
		if room -= len(raw) + 1; room < 0 {
			break
		}
		out.Members = append(out.Members, raw)
	}
	if next := offset + len(out.Members); next < d.Total {
		out.NextOffset = next
		out.Note = fmt.Sprintf("There are %d entries: call again with offset %d for the next ones.", d.Total, next)
	}
	return out, nil
}

func seriesChanged(res *service.SeriesChangeResult) (any, error) {
	changes, err := fitting(res.Changes, maxAnswer/2)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"id": res.ID, "title": clip(res.Title, 200), "members": res.Members, "changes": changes}
	notes := res.Notes
	if len(notes) > 20 {
		notes = append(notes[:20:20], fmt.Sprintf("… and %d more", len(res.Notes)-20))
	}
	if left := len(res.Changes) - len(changes); left > 0 {
		notes = append(notes, fmt.Sprintf("All changes were made; %d of them are not listed here. See the result with view_series.", left))
	}
	if len(notes) > 0 {
		out["notes"] = notes
	}
	return out, nil
}
