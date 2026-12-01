package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const serverInstructions = `Arza is the user's self-hosted personal library covering notes, schedule (events and tasks), files and photos, media (books, movies, shows, games, podcasts, articles), music, money, health/training, and optionally paired desktop computers.

- Read the arza://context resource (or call get_context) when you want the user's pinned context notes.
- Call describe_types before creating or updating an item type whose property keys you are unsure of.
- Link to any library item inside a Markdown body using [Title](arza:<uuid>).
- Prefer edit_body over update_item when changing part of a note so you do not overwrite the whole body.
- Locked items and locked folders are hidden from AI clients everywhere.
- Most library changes are logged in recent_activity and can be reversed with undo_activity.`

func boolPtr(b bool) *bool { return &b }

func NewHandler(svc *service.Service, version string) http.Handler {
	server := NewServer(svc, version)
	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{DisableLocalhostProtection: true})
}

func NewServer(svc *service.Service, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "arza",
		Version: version,
	}, &mcp.ServerOptions{
		Instructions: serverInstructions,
	})

	ro := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	roWorld := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(true)}
	writeSafe := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)}
	writeWorld := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)}
	destructive := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)}

	s.AddResource(&mcp.Resource{
		URI:         "arza://context",
		Name:        "context",
		Title:       "Pinned context notes",
		Description: "The user's pinned notes in Arza, intended as standing context for AI assistants.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		notes, err := svc.PinnedNotes(ctx)
		if err != nil {
			return nil, err
		}
		var b strings.Builder
		if len(notes) == 0 {
			b.WriteString("No pinned notes.\n")
		} else {
			for i, n := range notes {
				if i > 0 {
					b.WriteString("\n---\n\n")
				}
				fmt.Fprintf(&b, "# %s\n\n", n.Title)
				if n.Body != nil && strings.TrimSpace(*n.Body) != "" {
					b.WriteString(strings.TrimSpace(*n.Body))
					b.WriteByte('\n')
				}
			}
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{
				URI:      req.Params.URI,
				MIMEType: "text/markdown",
				Text:     b.String(),
			}},
		}, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_context",
		Description: "Read the user's pinned notes (same content as the arza://context resource) for standing context and preferences.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		notes, err := svc.PinnedNotes(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(notes), nil, nil
	})

	type describeTypesIn struct {
		Types []string `json:"types,omitempty" jsonschema:"Optional subset of type names to inspect (omit to list all types)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "describe_types",
		Description: "Inspect the schema (property keys, value kinds, enum options, and parent rules) for Arza item types.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in describeTypesIn) (*mcp.CallToolResult, any, error) {
		all := domain.Types()
		if len(in.Types) == 0 {
			return jsonResult(all), nil, nil
		}
		out := make([]*domain.EntityType, 0, len(in.Types))
		for _, t := range all {
			if slices.Contains(in.Types, t.Name) {
				out = append(out, t)
			}
		}
		return jsonResult(out), nil, nil
	})

	type searchIn struct {
		Query string   `json:"query" jsonschema:"Words to search for across titles, notes, and indexed documents"`
		Types []string `json:"types,omitempty" jsonschema:"Optional list of item types to filter by (e.g. note, file, movie, book, game, task)"`
		Limit int      `json:"limit,omitempty" jsonschema:"Maximum results (default 30)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search",
		Description: "Search across your Arza library (notes, schedule, media, ledgers, and indexed PDF/DOCX/EPUB/text files). Locked files are never returned.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.Search(ctx, in.Query, in.Types, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type listIn struct {
		Types    []string `json:"types,omitempty" jsonschema:"Item types to list (note, folder, event, task, file, file_folder, movie, show, book, game, podcast, article, episode, album, track, artist, playlist, workout, routine, measurement, health_day, money_account, transaction, budget)"`
		ParentID string   `json:"parent_id,omitempty" jsonschema:"Optional folder or parent item UUID"`
		Limit    int      `json:"limit,omitempty" jsonschema:"Maximum items to return (default 200, at most 500)"`
		Offset   int      `json:"offset,omitempty" jsonschema:"Number of items to skip for pagination (default 0)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_items",
		Description: "List items in your library by type or parent folder/show, with limit and offset pagination.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, any, error) {
		pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.ListEntities(ctx, store.ListFilter{
			Types: in.Types, ParentID: pid, Limit: in.Limit, Offset: in.Offset,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type idIn struct {
		ID string `json:"id" jsonschema:"Item UUID"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "get_item",
		Description: "Get an item's full details, markdown body, typed properties, metadata, linked relations, and backlinks.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.GetEntity(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		rels, _ := svc.ListRelations(ctx, id)
		links, _ := svc.EntityLinks(ctx, id)
		out := map[string]any{"item": e, "relations": rels}
		if links != nil {
			out["linked_items"] = links.Relations
			out["backlinks"] = links.Backlinks
		}
		return jsonResult(out), nil, nil
	})

	type createIn struct {
		Type       string         `json:"type" jsonschema:"Entity type from the library schema"`
		Title      string         `json:"title" jsonschema:"Item title"`
		Body       *string        `json:"body,omitempty" jsonschema:"Optional markdown body"`
		Properties map[string]any `json:"properties,omitempty" jsonschema:"Typed properties for the entity type"`
		ParentID   string         `json:"parent_id,omitempty" jsonschema:"Optional parent folder, task, or show UUID"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_item",
		Description: "Create a new typed item in the library (note, folder, event, task, movie, show, book, game, podcast, article, workout, routine, money_account, transaction, budget, playlist).",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, any, error) {
		pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.CreateEntity(ctx, service.CreateEntityInput{
			Type: in.Type, Title: in.Title, Body: in.Body, Properties: in.Properties, ParentID: pid,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(e), nil, nil
	})

	type updateIn struct {
		ID          string         `json:"id" jsonschema:"Item UUID"`
		Title       *string        `json:"title,omitempty" jsonschema:"New title"`
		Body        *string        `json:"body,omitempty" jsonschema:"New full markdown body (replaces existing body; prefer edit_body for partial edits)"`
		Properties  map[string]any `json:"properties,omitempty" jsonschema:"Property updates (set a key to null to clear)"`
		MoveTo      string         `json:"move_to,omitempty" jsonschema:"Move into folder or parent UUID"`
		ClearParent bool           `json:"clear_parent,omitempty" jsonschema:"Move out of its current folder"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_item",
		Description: "Update an existing item's title, full body, typed properties, or folder.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		moveTo, err := domain.ParseOptionalID("move_to", in.MoveTo)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.UpdateEntity(ctx, id, service.UpdateEntityInput{
			Title: in.Title, Body: in.Body, Properties: in.Properties, MoveTo: moveTo, ClearParent: in.ClearParent,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(e), nil, nil
	})

	type editBodyIn struct {
		ID         string `json:"id" jsonschema:"Item UUID"`
		Mode       string `json:"mode,omitempty" jsonschema:"Edit mode: replace (default), append, or prepend"`
		OldText    string `json:"old_text,omitempty" jsonschema:"Exact substring to replace (required for replace mode)"`
		NewText    string `json:"new_text" jsonschema:"Replacement text, or text to append/prepend"`
		ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"In replace mode, replace every occurrence instead of requiring a single unique match"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "edit_body",
		Description: "Make a targeted replace, append, or prepend edit to an item's Markdown body without rewriting the whole note.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in editBodyIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.EditEntityBody(ctx, id, in.OldText, in.NewText, in.ReplaceAll, in.Mode)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(e), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_item",
		Description: "Move an item to the trash. Can be undone via undo_activity or restore_entity.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		if err := svc.DeleteEntity(ctx, id); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"deleted": id}), nil, nil
	})

	type listTrashIn struct {
		Types  []string `json:"types,omitempty" jsonschema:"Optional item types to filter trash by"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Maximum trashed items to return (default 50, max 200)"`
		Offset int      `json:"offset,omitempty" jsonschema:"Number of items to skip"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_trash",
		Description: "List items currently in the trash (kept for 30 days before permanent purge). Locked items are never returned.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listTrashIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.ListTrash(ctx, in.Types, in.Limit, in.Offset)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "restore_entity",
		Description: "Restore a trashed item back into the library.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.RestoreEntity(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(e), nil, nil
	})

	type linkIn struct {
		SourceID string `json:"source_id" jsonschema:"Source item UUID (e.g. a file)"`
		TargetID string `json:"target_id" jsonschema:"Target item UUID (e.g. a book or game)"`
		Label    string `json:"label,omitempty" jsonschema:"Optional label"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "link_items",
		Description: "Link two library items together (for example, attaching an EPUB file to a book or a mod archive to a game).",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in linkIn) (*mcp.CallToolResult, any, error) {
		src, err := domain.ParseID("source_id", in.SourceID)
		if err != nil {
			return nil, nil, err
		}
		dst, err := domain.ParseID("target_id", in.TargetID)
		if err != nil {
			return nil, nil, err
		}
		if err := svc.LinkEntities(ctx, src, dst, domain.RelationAttachedTo, in.Label); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"linked": true}), nil, nil
	})

	type unlinkIn struct {
		SourceID string `json:"source_id" jsonschema:"Source item UUID"`
		TargetID string `json:"target_id" jsonschema:"Target item UUID"`
		Type     string `json:"type,omitempty" jsonschema:"Relation type (defaults to attached_to)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "unlink_items",
		Description: "Remove a link between two library items.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in unlinkIn) (*mcp.CallToolResult, any, error) {
		src, err := domain.ParseID("source_id", in.SourceID)
		if err != nil {
			return nil, nil, err
		}
		dst, err := domain.ParseID("target_id", in.TargetID)
		if err != nil {
			return nil, nil, err
		}
		if err := svc.UnlinkEntities(ctx, src, dst, in.Type); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"unlinked": true}), nil, nil
	})

	type readFileIn struct {
		ID     string `json:"id" jsonschema:"File UUID"`
		Offset int    `json:"offset,omitempty" jsonschema:"Character offset (default 0)"`
		Limit  int    `json:"limit,omitempty" jsonschema:"Characters to return (default 20000, max 30000)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "read_file",
		Description: "Read text from a stored document file (PDF, DOCX, EPUB, TXT, MD) on demand in chunks.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readFileIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		page, err := svc.ReadFileText(ctx, id, in.Offset, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(page), nil, nil
	})

	type scheduleIn struct {
		From string `json:"from,omitempty" jsonschema:"Start date YYYY-MM-DD"`
		To   string `json:"to,omitempty" jsonschema:"End date YYYY-MM-DD"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_schedule",
		Description: "List calendar events (including recurrences) and tasks in a date range.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in scheduleIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.ListSchedule(ctx, in.From, in.To, "")
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type completeTaskIn struct {
		ID   string `json:"id" jsonschema:"Task UUID"`
		Done *bool  `json:"done,omitempty" jsonschema:"True to mark done (default true), false to reopen"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_task",
		Description: "Mark a task completed (or advance a repeating task to its next due date).",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in completeTaskIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		done := true
		if in.Done != nil {
			done = *in.Done
		}
		res, err := svc.CompleteTask(ctx, id, done)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type catalogSearchIn struct {
		Kind  string `json:"kind" jsonschema:"Catalog kind: movie, show, book, game, podcast, or article"`
		Query string `json:"query" jsonschema:"Search query or article URL"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search_catalog",
		Description: "Search open media catalogs (Open Library, Wikipedia/Wikidata for movies and games, TVmaze, Apple Podcasts) before adding a title.",
		Annotations: roWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in catalogSearchIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.SearchCatalog(ctx, catalog.Kind(in.Kind), in.Query)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type addTitleIn struct {
		Kind       string `json:"kind" jsonschema:"Media kind: movie, show, book, game, podcast, or article"`
		ProviderID string `json:"provider_id" jsonschema:"Catalog id from search_catalog (or article URL)"`
		Status     string `json:"status,omitempty" jsonschema:"Initial status: want, in_progress, done, or dropped"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "add_title",
		Description: "Add a movie, show, book, game, podcast, or article from a catalog with automatic artwork, metadata, and episodes.",
		Annotations: writeWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in addTitleIn) (*mcp.CallToolResult, any, error) {
		e, existed, err := svc.AddTitle(ctx, catalog.Kind(in.Kind), in.ProviderID, in.Status)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"item": e, "already_in_library": existed}), nil, nil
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
		return jsonResult(e), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "up_next",
		Description: "List active TV shows and podcasts with the next unwatched or unlistened episode for each.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		res, err := svc.UpNext(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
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
		return jsonResult(res), nil, nil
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
		Description: "Apply an Open Library edition to a book, updating its cover, page count, ISBN, and edition_id.",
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
		return jsonResult(res), nil, nil
	})

	type setPlaylistIn struct {
		ID       string   `json:"id" jsonschema:"Playlist UUID"`
		TrackIDs []string `json:"track_ids" jsonschema:"Ordered list of track UUIDs to place in the playlist"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "set_playlist",
		Description: "Set the ordered list of tracks in a music playlist.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in setPlaylistIn) (*mcp.CallToolResult, any, error) {
		pid, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		tids := make([]uuid.UUID, 0, len(in.TrackIDs))
		for _, raw := range in.TrackIDs {
			tid, err := domain.ParseID("track_ids", raw)
			if err != nil {
				return nil, nil, err
			}
			tids = append(tids, tid)
		}
		if err := svc.SetPlaylistTracks(ctx, pid, tids); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"playlist_id": pid, "tracks": len(tids)}), nil, nil
	})

	type musicStatsIn struct {
		Days int `json:"days,omitempty" jsonschema:"Optional trailing day window (e.g. 30 or 365; omit or 0 for all time)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "music_stats",
		Description: "Get music listening stats: total plays, listening time, top tracks, top artists, and recent plays.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in musicStatsIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.MusicStats(ctx, in.Days)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type monthIn struct {
		Month string `json:"month,omitempty" jsonschema:"Month YYYY-MM (defaults to current month)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "money_summary",
		Description: "Get account balances, monthly spending vs budgets, and recurring bills total.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in monthIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.MoneySummary(ctx, in.Month)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "training_summary",
		Description: "Get recent workouts, weekly volume, routines, body measurements, and Health Connect daily summaries.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		res, err := svc.TrainingSummary(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type actIn struct {
		Limit int `json:"limit,omitempty" jsonschema:"Number of entries (default 30)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "recent_activity",
		Description: "View recent changes made in the library by you or AI clients.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in actIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.ListActivity(ctx, nil, "", in.Limit, 0)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "undo_activity",
		Description: "Undo a recent change from recent_activity (can trash a newly created item or revert an edit).",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		if err := svc.UndoActivity(ctx, id); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"undone": id}), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "settings",
		Description: "Read Arza preferences (currency, time zone, weight unit, theme, computer access flag).",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		res, err := svc.GetSettings(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type changeSettingIn struct {
		Key   string `json:"key" jsonschema:"Setting key (currency, time_zone, weight_unit, theme)"`
		Value any    `json:"value" jsonschema:"New setting value"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "change_setting",
		Description: "Update a non-secret preference setting.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in changeSettingIn) (*mcp.CallToolResult, any, error) {
		if err := svc.UpdateSetting(ctx, in.Key, in.Value); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"updated": in.Key}), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_computers",
		Description: "List desktop computers paired via the Arza tray service and whether each is online.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		devs, err := svc.ListDevices(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{
			"enabled":   svc.GetSettingBool(ctx, "allow_computers"),
			"computers": devs,
		}), nil, nil
	})

	type compShellIn struct {
		Computer string `json:"computer,omitempty" jsonschema:"Computer name or UUID (defaults to the most recently connected computer)"`
		Command  string `json:"command" jsonschema:"Shell command to execute on the computer"`
		Cwd      string `json:"cwd,omitempty" jsonschema:"Optional working directory"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "computer_run_shell",
		Description: "Run a shell command on a connected computer. Requires 'Can use my computers' enabled in Settings.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in compShellIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.CallComputer(ctx, in.Computer, "shell", map[string]any{"command": in.Command, "cwd": in.Cwd})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type compReadIn struct {
		Computer string `json:"computer,omitempty" jsonschema:"Computer name or UUID"`
		Path     string `json:"path" jsonschema:"Absolute path to read"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "computer_read_file",
		Description: "Read a file from a connected computer. Requires 'Can use my computers' enabled in Settings.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in compReadIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.CallComputer(ctx, in.Computer, "read_file", map[string]any{"path": in.Path})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type compWriteIn struct {
		Computer string `json:"computer,omitempty" jsonschema:"Computer name or UUID"`
		Path     string `json:"path" jsonschema:"Absolute path to write"`
		Content  string `json:"content" jsonschema:"UTF-8 file content"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "computer_write_file",
		Description: "Write a file on a connected computer. Requires 'Can use my computers' enabled in Settings.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in compWriteIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.CallComputer(ctx, in.Computer, "write_file", map[string]any{"path": in.Path, "content": in.Content})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type compListIn struct {
		Computer string `json:"computer,omitempty" jsonschema:"Computer name or UUID"`
		Path     string `json:"path" jsonschema:"Directory path to list"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "computer_list_dir",
		Description: "List files in a directory on a connected computer. Requires 'Can use my computers' enabled in Settings.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in compListIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.CallComputer(ctx, in.Computer, "list_dir", map[string]any{"path": in.Path})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	return s
}

func jsonResult(v any) *mcp.CallToolResult {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprint(v)}},
		}
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: string(b)}},
	}
}
