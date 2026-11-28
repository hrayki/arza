package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func boolPtr(b bool) *bool { return &b }

func NewHandler(svc *service.Service, version string) http.Handler {
	server := NewServer(svc, version)
	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return server
	}, nil)
}

func NewServer(svc *service.Service, version string) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:    "arza",
		Version: version,
	}, nil)

	ro := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)}
	roWorld := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(true)}
	writeSafe := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(false)}
	writeWorld := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(false), OpenWorldHint: boolPtr(true)}
	destructive := &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(false)}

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
		Types    []string `json:"types,omitempty" jsonschema:"Item types to list (note, folder, event, task, file, file_folder, movie, show, book, game, podcast, article, episode, album, track, artist, playlist, recipe, meal, food, workout, routine, activity, measurement, health_day, money_account, transaction, budget)"`
		ParentID string   `json:"parent_id,omitempty" jsonschema:"Optional folder or parent item UUID"`
		Tag      string   `json:"tag,omitempty" jsonschema:"Optional tag name"`
		Limit    int      `json:"limit,omitempty" jsonschema:"Maximum items to return (default 100)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_items",
		Description: "List items in your library by type, parent folder/show, or tag.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listIn) (*mcp.CallToolResult, any, error) {
		pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.ListEntities(ctx, store.ListFilter{
			Types: in.Types, ParentID: pid, Tag: in.Tag, Limit: in.Limit,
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
		Description: "Get an item's full details, markdown body, typed properties, metadata, and linked relations.",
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
		return jsonResult(map[string]any{"item": e, "relations": rels}), nil, nil
	})

	type createIn struct {
		Type       string         `json:"type" jsonschema:"Entity type from the library schema"`
		Title      string         `json:"title" jsonschema:"Item title"`
		Body       *string        `json:"body,omitempty" jsonschema:"Optional markdown body"`
		Properties map[string]any `json:"properties,omitempty" jsonschema:"Typed properties for the entity type"`
		ParentID   string         `json:"parent_id,omitempty" jsonschema:"Optional parent folder, task, or show UUID"`
		Tags       []string       `json:"tags,omitempty" jsonschema:"Optional tags"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_item",
		Description: "Create a new typed item in the library (note, folder, event, task, movie, show, book, game, podcast, article, recipe, meal, food, workout, routine, money_account, transaction, budget, playlist).",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createIn) (*mcp.CallToolResult, any, error) {
		pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.CreateEntity(ctx, service.CreateEntityInput{
			Type: in.Type, Title: in.Title, Body: in.Body, Properties: in.Properties, ParentID: pid, Tags: in.Tags,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(e), nil, nil
	})

	type updateIn struct {
		ID          string         `json:"id" jsonschema:"Item UUID"`
		Title       *string        `json:"title,omitempty" jsonschema:"New title"`
		Body        *string        `json:"body,omitempty" jsonschema:"New markdown body"`
		Properties  map[string]any `json:"properties,omitempty" jsonschema:"Property updates (set a key to null to clear)"`
		MoveTo      string         `json:"move_to,omitempty" jsonschema:"Move into folder or parent UUID"`
		ClearParent bool           `json:"clear_parent,omitempty" jsonschema:"Move out of its current folder"`
		Tags        *[]string      `json:"tags,omitempty" jsonschema:"Replace tags"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_item",
		Description: "Update an existing item's title, body, typed properties, folder, or tags.",
		Annotations: writeSafe,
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
			Title: in.Title, Body: in.Body, Properties: in.Properties, MoveTo: moveTo, ClearParent: in.ClearParent, Tags: in.Tags,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(e), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "delete_item",
		Description: "Move an item to the trash. Can be undone via undo_activity.",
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
		res, err := svc.ListSchedule(ctx, in.From, in.To)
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

	type foodLookupIn struct {
		Query   string `json:"query,omitempty" jsonschema:"Food name to search in personal foods and USDA"`
		Barcode string `json:"barcode,omitempty" jsonschema:"Product barcode digits"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "food_lookup",
		Description: "Search personal foods, USDA plain foods, or Open Food Facts by barcode.",
		Annotations: roWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in foodLookupIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.LookupFood(ctx, in.Query, in.Barcode)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type dateIn struct {
		Date string `json:"date,omitempty" jsonschema:"Day YYYY-MM-DD (defaults to today)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "food_day",
		Description: "Get calories, macros, targets, and meals logged for a day.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dateIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.FoodDaySummary(ctx, in.Date)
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
		res, err := svc.ListActivity(ctx, nil, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "undo_activity",
		Description: "Undo a recent change from recent_activity.",
		Annotations: writeSafe,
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
		Description: "Read non-secret Arza preferences (currency, time zone, calorie targets, hidden ledgers, computer access flag).",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		res, err := svc.GetSettings(ctx)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type changeSettingIn struct {
		Key   string `json:"key" jsonschema:"Setting key (currency, time_zone, calorie_target, protein_target, hidden_ledgers, theme)"`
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
		Computer string `json:"computer,omitempty" jsonschema:"Computer name or UUID (defaults to the first online computer)"`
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
		Annotations: ro,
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

	_ = uuid.Nil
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
