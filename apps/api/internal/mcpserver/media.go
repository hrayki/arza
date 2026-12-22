package mcpserver

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerMedia(s *mcp.Server, svc *service.Service) {
	type catalogSearchIn struct {
		Kind  string `json:"kind" jsonschema:"Catalog kind: movie, show, book, game, or podcast"`
		Query string `json:"query" jsonschema:"Search query"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "search_catalog",
		Description: "Search open media catalogs (Open Library, Wikipedia/Wikidata for movies and games, TVmaze, Apple Podcasts) before adding a title. Articles have no catalog: add one with add_title and its URL.",
		Annotations: readsOutside,
		Meta:        showsUI(pickerURI),
	}, func(ctx context.Context, in catalogSearchIn) (any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, domain.Invalid("query", "say what to search for")
		}
		res, err := svc.SearchCatalog(ctx, catalog.Kind(in.Kind), in.Query)
		if err != nil {
			return nil, err
		}
		return reply{data: res, viewData: func() (mcp.Meta, error) { return pickerMeta(ctx, svc, res) }}, nil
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
	add(s, svc, &mcp.Tool{
		Name:        "add_title",
		Description: "Add a movie, show, book, game, podcast, or article from a catalog with automatic artwork, metadata, and episodes. A title in the trash is restored instead.",
		Annotations: fetchesOnce,
	}, func(ctx context.Context, in addTitleIn) (any, error) {
		if len(in.Items) == 0 {
			return svc.AddTitleWith(ctx, service.TitleRequest{Kind: catalog.Kind(in.Kind), ProviderID: in.ProviderID, Status: in.Status})
		}
		if in.Kind != "" || in.ProviderID != "" || in.Status != "" {
			return nil, domain.Invalid("items", "give each title its own kind, provider_id and status; nothing goes beside items")
		}
		return eachOf(in.Items, func(it addEachIn) (any, bool) {
			sid, err := domain.ParseOptionalID("series_id", it.SeriesID)
			if err == nil {
				var res *service.TitleResult
				if res, err = svc.AddTitleWith(ctx, service.TitleRequest{
					Kind: catalog.Kind(it.Kind), ProviderID: it.ProviderID, Status: it.Status, Title: it.Title,
					SeriesID: sid, Position: it.Position, Label: it.Label,
				}); err == nil {
					return res, false
				}
			}
			_, why := svc.Explain(ctx, "add_title", err)
			return service.TitleResult{ProviderID: it.ProviderID, Error: why}, true
		}), nil
	})

	type toggleEpIn struct {
		ID   string `json:"id" jsonschema:"Episode UUID"`
		Done bool   `json:"done" jsonschema:"Whether the episode has been watched or listened to"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "toggle_episode",
		Description: "Mark a TV show or podcast episode as done or not done.",
		Annotations: addsOnce,
	}, func(ctx context.Context, in toggleEpIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		e, err := svc.SetEpisodeDone(ctx, id, in.Done)
		if err != nil {
			return nil, err
		}
		return changed(e, nil, map[string]any{"done": nil}), nil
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
	add(s, svc, &mcp.Tool{
		Name:        "up_next",
		Description: "List what's next: the next episode of each active show and podcast, and the next title to start in each started series (in series order).",
		Annotations: reads,
	}, func(ctx context.Context, _ struct{}) (any, error) {
		res, err := svc.UpNext(ctx)
		if err != nil {
			return nil, err
		}
		items := make([]domain.EntitySummary, 0, len(res))
		for _, u := range res {
			items = append(items, u.Item)
		}
		rows, err := svc.Rows(ctx, items)
		if err != nil {
			return nil, err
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
		return out, nil
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "show_progress",
		Description: "Get watched/total episode counts per season and the next episode for a TV show or podcast.",
		Annotations: reads,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		res, err := svc.ShowProgress(ctx, id)
		if err != nil {
			return nil, err
		}
		out := summaryBrief(res.Item)
		out["watched"], out["total"], out["seasons"] = res.Watched, res.Total, res.Seasons
		if res.NextEpisode != nil {
			out["next"] = episodeBrief(*res.NextEpisode)
		}
		return out, nil
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "refresh_media",
		Description: "Fetch new episodes and updated air status for a TV show or podcast from its catalog source.",
		Annotations: fetchesOnce,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		res, err := svc.RefreshTitle(ctx, id, true)
		if err != nil {
			return nil, err
		}
		return res, nil
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "list_editions",
		Description: "List available Open Library editions (covers, page counts, formats, ISBNs) for a book in your library.",
		Annotations: readsOutside,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		res, err := svc.ListBookEditions(ctx, id)
		if err != nil {
			return nil, err
		}
		return res, nil
	})

	type setEditionIn struct {
		ID        string `json:"id" jsonschema:"Book UUID"`
		EditionID string `json:"edition_id" jsonschema:"Open Library edition id (e.g. OL12345M) from list_editions"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "set_edition",
		Description: "Apply an Open Library edition to a book, updating its title, year, cover, page count, ISBN, and edition_id.",
		Annotations: replacesFromOutside,
	}, func(ctx context.Context, in setEditionIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		res, err := svc.SetBookEdition(ctx, id, in.EditionID)
		if err != nil {
			return nil, err
		}
		out := changed(res, &res.Title, map[string]any{"edition_id": nil})
		out.Year, out.Pages = res.Metadata["year"], res.Metadata["pages"]
		return out, nil
	})
}
