package mcpserver

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerMedia(s *mcp.Server, svc *service.Service) {
	type catalogSearchIn struct {
		Kind  string `json:"kind" jsonschema:"Catalog kind: movie, show, book, game, podcast, or article"`
		Query string `json:"query" jsonschema:"Search query or article URL"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_catalog",
		Description: "Search open media catalogs (Open Library, Wikipedia/Wikidata for movies and games, TVmaze, Apple Podcasts) before adding a title.",
		Annotations: roWorld,
		Meta:        showsUI(pickerURI),
	}, func(ctx context.Context, req *mcp.CallToolRequest, in catalogSearchIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.SearchCatalog(ctx, catalog.Kind(in.Kind), in.Query)
		if err != nil {
			return nil, nil, err
		}
		out := jsonResult(res)
		if rendersApps(req) {
			if out.Meta, err = pickerMeta(ctx, svc, res); err != nil {
				return nil, nil, err
			}
		}
		return out, nil, nil
	})

	type addEachIn struct {
		Kind       string   `json:"kind"`
		ProviderID string   `json:"provider_id"`
		Status     string   `json:"status,omitempty"`
		Title      string   `json:"title,omitempty" jsonschema:"Title to use instead of the catalog's"`
		SeriesID   string   `json:"series_id,omitempty" jsonschema:"Series UUID to add it to, at position (default: the end) with label"`
		Position   *float64 `json:"position,omitempty"`
		Label      string   `json:"label,omitempty"`
	}
	type addTitleIn struct {
		Kind       string      `json:"kind,omitempty" jsonschema:"Media kind: movie, show, book, game, podcast, or article"`
		ProviderID string      `json:"provider_id,omitempty" jsonschema:"Catalog id from search_catalog (or article URL)"`
		Status     string      `json:"status,omitempty" jsonschema:"Initial status: want, in_progress, done, or dropped"`
		Items      []addEachIn `json:"items,omitempty" jsonschema:"Instead of kind and provider_id: several titles; each succeeds or fails on its own"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_title",
		Description: "Add a movie, show, book, game, podcast, or article from a catalog with automatic artwork, metadata, and episodes. A title in the trash is restored instead.",
		Annotations: writeWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addTitleIn) (*mcp.CallToolResult, any, error) {
		if len(in.Items) == 0 {
			res := svc.AddTitles(ctx, []service.TitleRequest{{Kind: catalog.Kind(in.Kind), ProviderID: in.ProviderID, Status: in.Status}})
			if res[0].Error != "" {
				return nil, nil, fmt.Errorf("%s", res[0].Error)
			}
			return jsonResult(res[0]), nil, nil
		}
		if in.ProviderID != "" {
			return nil, nil, domain.Invalid("items", "give either provider_id or items, not both")
		}
		out := make([]service.TitleResult, 0, len(in.Items))
		for _, it := range in.Items {
			sid, err := domain.ParseOptionalID("series_id", it.SeriesID)
			if err != nil {
				out = append(out, service.TitleResult{ProviderID: it.ProviderID, Error: err.Error()})
				continue
			}
			out = append(out, svc.AddTitles(ctx, []service.TitleRequest{{
				Kind: catalog.Kind(it.Kind), ProviderID: it.ProviderID, Status: it.Status, Title: it.Title,
				SeriesID: sid, Position: it.Position, Label: it.Label,
			}})...)
		}
		return jsonResult(out), nil, nil
	})

	type toggleEpIn struct {
		ID   string `json:"id" jsonschema:"Episode UUID"`
		Done bool   `json:"done" jsonschema:"Whether the episode has been watched or listened to"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "toggle_episode",
		Description: "Mark a TV show or podcast episode as done or not done.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in toggleEpIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.SetEpisodeDone(ctx, id, in.Done)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(changed(e, nil, map[string]any{"done": nil})), nil, nil
	})

	type upNextRow struct {
		ID      uuid.UUID             `json:"id"`
		Type    string                `json:"type"`
		Title   string                `json:"title"`
		Status  string                `json:"status,omitempty"`
		By      string                `json:"by,omitempty"`
		Year    int                   `json:"year,omitempty"`
		Next    map[string]any        `json:"next,omitempty"`
		Watched *int                  `json:"watched,omitempty"`
		Total   *int                  `json:"total,omitempty"`
		Series  *service.UpNextSeries `json:"series,omitempty"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "up_next",
		Description: "List what's next: the next episode of each active show and podcast, and the next title to start in each started series (in series order).",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		res, err := svc.UpNext(ctx)
		if err != nil {
			return nil, nil, err
		}
		items := make([]domain.EntitySummary, 0, len(res))
		for _, u := range res {
			items = append(items, u.Item)
		}
		rows, err := svc.Rows(ctx, items)
		if err != nil {
			return nil, nil, err
		}
		out := make([]upNextRow, 0, len(res))
		for i, u := range res {
			row := rows[i]
			r := upNextRow{ID: row.ID, Type: row.Type, Title: row.Title, Status: row.Status, By: row.By, Year: row.Year, Series: u.Series}
			if u.NextEpisode != nil {
				r.Next = episodeBrief(*u.NextEpisode)
				r.Watched, r.Total = &u.Watched, &u.Total
			}
			out = append(out, r)
		}
		return jsonResult(out), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "show_progress",
		Description: "Get watched/total episode counts per season and the next episode for a TV show or podcast.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.ShowProgress(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		out := summaryBrief(res.Item)
		out["watched"], out["total"], out["seasons"] = res.Watched, res.Total, res.Seasons
		if res.NextEpisode != nil {
			out["next"] = episodeBrief(*res.NextEpisode)
		}
		return jsonResult(out), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "refresh_media",
		Description: "Fetch new episodes and updated air status for a TV show or podcast from its catalog source.",
		Annotations: writeWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.RefreshTitle(ctx, id, true)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_editions",
		Description: "List available Open Library editions (covers, page counts, formats, ISBNs) for a book in your library.",
		Annotations: roWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.ListBookEditions(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type setEditionIn struct {
		ID        string `json:"id" jsonschema:"Book UUID"`
		EditionID string `json:"edition_id" jsonschema:"Open Library edition id (e.g. OL12345M) from list_editions"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "set_edition",
		Description: "Apply an Open Library edition to a book, updating its title, year, cover, page count, ISBN, and edition_id.",
		Annotations: writeWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setEditionIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.SetBookEdition(ctx, id, in.EditionID)
		if err != nil {
			return nil, nil, err
		}
		out := changed(res, &res.Title, map[string]any{"edition_id": nil})
		out.Year, out.Pages = res.Metadata["year"], res.Metadata["pages"]
		return jsonResult(out), nil, nil
	})
}
