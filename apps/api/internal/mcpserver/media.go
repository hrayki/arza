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
		Kind  catalog.Kind `json:"kind"`
		Query string       `json:"query"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "search_catalog",
		Description: "Find a movie, show, book, game or podcast in open catalogs, to add with add_title. Articles have no catalog: add one by its URL.",
		Annotations: readsOutside,
		Meta:        showsUI(pickerURI),
	}, func(ctx context.Context, in catalogSearchIn) (any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, domain.Invalid("query", "say what to search for")
		}
		res, err := svc.SearchCatalog(ctx, in.Kind, in.Query)
		if err != nil {
			return nil, err
		}
		found, err := listed(res, 0, false, "")
		if err != nil {
			return nil, err
		}
		if len(found.Items) < len(res) {
			found.NextOffset, found.Note = 0, "Not every match fits here; search for more exact words to see fewer."
		}
		return reply{data: found, viewData: func() (mcp.Meta, error) { return pickerMeta(ctx, svc, res) }}, nil
	})

	type addEachIn struct {
		Kind       catalog.Kind  `json:"kind"`
		ProviderID string        `json:"provider_id"`
		Status     domain.Status `json:"status,omitempty"`
		Title      string        `json:"title,omitempty" jsonschema:"Instead of the catalog's title"`
		SeriesID   string        `json:"series_id,omitempty" jsonschema:"Series to add it to, at the end unless position is given"`
		Position   *float64      `json:"position,omitempty"`
		Label      string        `json:"label,omitempty"`
	}
	type addTitleIn struct {
		Kind       catalog.Kind  `json:"kind,omitempty"`
		ProviderID string        `json:"provider_id,omitempty" jsonschema:"id from search_catalog, or an article's URL"`
		Status     domain.Status `json:"status,omitempty" jsonschema:"Default want"`
		Items      []addEachIn   `json:"items,omitempty" jsonschema:"Instead of kind and provider_id: several titles; each succeeds or fails on its own"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "add_title",
		Description: "Add a movie, show, book, game, podcast or article with its cover, details and episodes, or up to 25 at once. One that is in the trash is restored.",
		Annotations: fetchesOnce,
	}, func(ctx context.Context, in addTitleIn) (any, error) {
		if len(in.Items) == 0 {
			return svc.AddTitleWith(ctx, service.TitleRequest{Kind: in.Kind, ProviderID: in.ProviderID, Status: in.Status})
		}
		if in.Kind != "" || in.ProviderID != "" || in.Status != "" {
			return nil, domain.Invalid("items", "give each title its own kind, provider_id and status; nothing goes beside items")
		}
		return eachOf(in.Items, 25, func(it addEachIn) (any, bool) {
			sid, err := domain.ParseOptionalID("series_id", it.SeriesID)
			if err == nil {
				var res *service.TitleResult
				if res, err = svc.AddTitleWith(ctx, service.TitleRequest{
					Kind: it.Kind, ProviderID: it.ProviderID, Status: it.Status, Title: it.Title,
					SeriesID: sid, Position: it.Position, Label: it.Label,
				}); err == nil {
					return res, false
				}
			}
			_, why := svc.Explain(ctx, "add_title", err)
			return service.TitleResult{ProviderID: it.ProviderID, Error: why}, true
		})
	})

	type toggleEpIn struct {
		ID   string `json:"id"`
		Done bool   `json:"done"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "toggle_episode",
		Description: "Mark a show or podcast episode as done or not done.",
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
		return confirmed(e, domain.Read[domain.EpisodeProperties](e.Properties)), nil
	})

	type upNextRow struct {
		ID      uuid.UUID             `json:"id"`
		Type    domain.Type           `json:"type"`
		Title   string                `json:"title"`
		Status  domain.Status         `json:"status,omitempty"`
		By      string                `json:"by,omitempty"`
		Year    int                   `json:"year,omitempty"`
		Next    *episodeRow           `json:"next,omitempty"`
		Watched *int                  `json:"watched,omitempty"`
		Total   *int                  `json:"total,omitempty"`
		Series  *service.UpNextSeries `json:"series,omitempty"`
	}
	type offsetIn struct {
		Offset int `json:"offset,omitempty" jsonschema:"Entries to skip"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "up_next",
		Description: "List the next episode of each show and podcast in progress, the next title of each started series, and the other books, games and movies in progress.",
		Annotations: reads,
	}, func(ctx context.Context, in offsetIn) (any, error) {
		offset, _, err := window(in.Offset, 0, 0, 0)
		if err != nil {
			return nil, err
		}
		res, err := svc.UpNext(ctx)
		if err != nil {
			return nil, err
		}
		res = after(res, offset)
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
		return listed(out, offset, false, "")
	})

	type progressAnswer struct {
		ID      uuid.UUID                `json:"id"`
		Type    domain.Type              `json:"type"`
		Title   string                   `json:"title"`
		Status  domain.Status            `json:"status,omitempty"`
		Watched int                      `json:"watched"`
		Total   int                      `json:"total"`
		Seasons []service.SeasonProgress `json:"seasons"`
		Next    *episodeRow              `json:"next,omitempty"`
	}
	addByID(s, svc, &mcp.Tool{
		Name:        "show_progress",
		Description: "Count watched and total episodes per season of a show or podcast, and get the next one.",
		Annotations: reads,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		res, err := svc.ShowProgress(ctx, id)
		if err != nil {
			return nil, err
		}
		out := progressAnswer{
			ID: res.Item.ID, Type: res.Item.Type, Title: res.Item.Title,
			Status:  domain.Read[domain.TitleProperties](res.Item.Properties).Status,
			Watched: res.Watched, Total: res.Total, Seasons: res.Seasons,
		}
		if res.NextEpisode != nil {
			out.Next = episodeBrief(*res.NextEpisode)
		}
		return out, nil
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "refresh_media",
		Description: "Fetch new episodes and the air status of a show or podcast from its catalog.",
		Annotations: fetchesOnce,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		res, err := svc.RefreshTitle(ctx, id, true)
		if err != nil {
			return nil, err
		}
		return res, nil
	})

	type editionsIn struct {
		ID     string `json:"id"`
		Offset int    `json:"offset,omitempty" jsonschema:"Editions to skip"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "list_editions",
		Description: "List a book's Open Library editions, with covers, pages, formats and ISBNs.",
		Annotations: readsOutside,
	}, func(ctx context.Context, in editionsIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		offset, _, err := window(in.Offset, 0, 0, 0)
		if err != nil {
			return nil, err
		}
		res, err := svc.ListBookEditions(ctx, id)
		if err != nil {
			return nil, err
		}
		return listed(after(res, offset), offset, false, "")
	})

	type setEditionIn struct {
		ID        string `json:"id" jsonschema:"Book UUID"`
		EditionID string `json:"edition_id" jsonschema:"From list_editions, e.g. OL12345M"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "set_edition",
		Description: "Set a book's edition, which replaces its title, year, cover, page count and ISBN.",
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
		book := domain.Read[domain.BookMetadata](res.Metadata)
		out := confirmed(res, domain.BookProperties{EditionID: domain.Read[domain.BookProperties](res.Properties).EditionID})
		out.Changed["title"], out.Year, out.Pages = res.Title, book.Year, book.Pages
		return out, nil
	})
}
