package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSeries(s *mcp.Server, svc *service.Service) {
	type seriesEntryIn struct {
		ID       string   `json:"id" jsonschema:"Item UUID matching the series kind"`
		Position *float64 `json:"position,omitempty" jsonschema:"Optional sort position (defaults to 1-based list order)"`
		Label    string   `json:"label,omitempty" jsonschema:"Optional volume label (e.g. Book 1, Vol. 2, Part 3)"`
	}
	type seriesEditIn struct {
		ID       string   `json:"id"`
		Position *float64 `json:"position,omitempty"`
		Label    string   `json:"label,omitempty"`
	}
	type setSeriesIn struct {
		ID     string          `json:"id" jsonschema:"Series UUID"`
		Items  []seriesEntryIn `json:"items,omitempty" jsonschema:"Ordered entries replacing the whole series"`
		Add    []seriesEditIn  `json:"add,omitempty" jsonschema:"Entries to add, at the end unless a position is given"`
		Move   []seriesEditIn  `json:"move,omitempty" jsonschema:"Members to give a new position or label"`
		Remove []string        `json:"remove,omitempty" jsonschema:"Member UUIDs to take out"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "set_series",
		Description: "Change the ordered entries and optional volume labels of a media series: replace them all with items, or add, move and remove some (every entry must match the series kind). With only id it changes nothing, and shows the user the series to reorder where the client can.",
		Annotations: writeSafe,
		Meta:        showsUI(seriesURI),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setSeriesIn) (*mcp.CallToolResult, any, error) {
		sid, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		if in.Items == nil && len(in.Add)+len(in.Move)+len(in.Remove) == 0 {
			d, err := svc.GetSeries(ctx, sid)
			if err != nil {
				return nil, nil, err
			}
			return jsonResult(service.SeriesChangeResult{ID: sid, Title: d.Series.Title, Members: d.Total}), nil, nil
		}
		entries := func(field string, list []seriesEditIn) ([]service.SeriesEntryInput, error) {
			out := make([]service.SeriesEntryInput, 0, len(list))
			for _, item := range list {
				id, err := domain.ParseID(field+".id", item.ID)
				if err != nil {
					return nil, err
				}
				out = append(out, service.SeriesEntryInput{ID: id, Position: item.Position, Label: item.Label})
			}
			return out, nil
		}
		items := make([]seriesEditIn, 0, len(in.Items))
		for _, it := range in.Items {
			items = append(items, seriesEditIn(it))
		}
		var ch service.SeriesChange
		if ch.Replace, err = entries("items", items); err != nil {
			return nil, nil, err
		}
		if ch.Add, err = entries("add", in.Add); err != nil {
			return nil, nil, err
		}
		if ch.Move, err = entries("move", in.Move); err != nil {
			return nil, nil, err
		}
		for _, raw := range in.Remove {
			id, err := domain.ParseID("remove", raw)
			if err != nil {
				return nil, nil, err
			}
			ch.Remove = append(ch.Remove, id)
		}
		ch.ReplaceAll = in.Items != nil
		if ch.ReplaceAll && len(ch.Add)+len(ch.Move)+len(ch.Remove) > 0 {
			return nil, nil, domain.Invalid("items", "give either items or add, move and remove, not both")
		}
		res, err := svc.ChangeSeries(ctx, sid, ch)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})
}
