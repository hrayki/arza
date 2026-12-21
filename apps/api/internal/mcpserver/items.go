package mcpserver

import (
	"context"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func registerItems(s *mcp.Server, svc *service.Service) {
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
		Query  string   `json:"query" jsonschema:"Words to search for across titles, people, series, notes, and indexed documents"`
		Types  []string `json:"types,omitempty" jsonschema:"Optional list of item types to filter by (e.g. note, file, movie, book, game, task)"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Maximum results (default 30, at most 100)"`
		Detail bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "search",
		Description: "Search across your Arza library (notes, schedule, media, music, and indexed PDF/DOCX/EPUB/text files). Locked files are never returned.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.Search(ctx, in.Query, in.Types, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return rowsResult(ctx, svc, res, in.Detail)
	})

	type listIn struct {
		Types    []string `json:"types,omitempty" jsonschema:"Item types to list (note, folder, event, task, file, file_folder, movie, show, book, game, podcast, article, episode, album, track, artist, playlist)"`
		ParentID string   `json:"parent_id,omitempty" jsonschema:"Optional folder or parent item UUID"`
		Limit    int      `json:"limit,omitempty" jsonschema:"Maximum items to return (default 200, at most 500)"`
		Offset   int      `json:"offset,omitempty" jsonschema:"Number of items to skip for pagination (default 0)"`
		Detail   bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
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
		return rowsResult(ctx, svc, res, in.Detail)
	})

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
		rels, err := svc.ListRelations(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		links, err := svc.EntityLinks(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"item": e, "relations": rels, "linked_items": links.Relations, "backlinks": links.Backlinks}), nil, nil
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
		Description: "Create a new typed item in the library (note, folder, event, task, movie, show, book, game, podcast, article, series, playlist).",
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
		return jsonResult(brief(e)), nil, nil
	})

	type updateEachIn struct {
		ID         string         `json:"id"`
		Title      *string        `json:"title,omitempty"`
		Properties map[string]any `json:"properties,omitempty"`
	}
	type updateIn struct {
		ID          string         `json:"id,omitempty" jsonschema:"Item UUID"`
		Title       *string        `json:"title,omitempty" jsonschema:"New title"`
		Body        *string        `json:"body,omitempty" jsonschema:"New full markdown body (replaces existing body; prefer edit_body for partial edits)"`
		Properties  map[string]any `json:"properties,omitempty" jsonschema:"Property updates (set a key to null to clear)"`
		MoveTo      string         `json:"move_to,omitempty" jsonschema:"Move into folder or parent UUID"`
		ClearParent bool           `json:"clear_parent,omitempty" jsonschema:"Move out of its current folder"`
		Items       []updateEachIn `json:"items,omitempty" jsonschema:"Instead of id: several items, each with its own title and properties; each succeeds or fails on its own"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "update_item",
		Description: "Update an existing item's title, full body, typed properties, or folder, or the title and properties of several items at once.",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in updateIn) (*mcp.CallToolResult, any, error) {
		if len(in.Items) > 0 {
			if in.ID != "" {
				return nil, nil, domain.Invalid("items", "give either id or items, not both")
			}
			out := make([]any, 0, len(in.Items))
			for _, it := range in.Items {
				id, err := domain.ParseID("items.id", it.ID)
				if err == nil {
					var e *domain.Entity
					if e, err = svc.UpdateEntity(ctx, id, service.UpdateEntityInput{Title: it.Title, Properties: it.Properties}); err == nil {
						out = append(out, changed(e, it.Title, it.Properties))
						continue
					}
				}
				out = append(out, map[string]any{"id": it.ID, "error": err.Error()})
			}
			return jsonResult(out), nil, nil
		}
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
		out := changed(e, in.Title, in.Properties)
		if in.Body != nil {
			n := len([]rune(*in.Body))
			out.BodyChars = &n
		}
		if moveTo != nil || in.ClearParent {
			if out.Changed == nil {
				out.Changed = map[string]any{}
			}
			out.Changed["parent_id"] = e.ParentID
		}
		return jsonResult(out), nil, nil
	})

	type editBodyIn struct {
		ID         string `json:"id" jsonschema:"Item UUID"`
		Mode       string `json:"mode,omitempty" jsonschema:"Edit mode: replace (default), append, prepend, or (text files only) overwrite"`
		OldText    string `json:"old_text,omitempty" jsonschema:"Exact substring to replace (required for replace mode)"`
		NewText    string `json:"new_text" jsonschema:"Replacement text, or text to append/prepend"`
		ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"In replace mode, replace every occurrence instead of requiring a single unique match"`
		Version    *int   `json:"version,omitempty" jsonschema:"Version from get_item or read_file; refuses the edit if it changed since (required to overwrite)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "edit_body",
		Description: "Make a targeted replace, append, or prepend edit to an item's Markdown body, or to a text file's content, without rewriting all of it.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in editBodyIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.EditText(ctx, id, service.FileEditInput{
			Mode: in.Mode, OldText: in.OldText, NewText: in.NewText, ReplaceAll: in.ReplaceAll, Version: in.Version,
		})
		if err != nil {
			return nil, nil, err
		}
		if e.Type == "file" {
			out := fileBrief(e)
			out.Version = e.Version
			return jsonResult(out), nil, nil
		}
		out := brief(e)
		if e.Body != nil {
			n := len([]rune(*e.Body))
			out.BodyChars = &n
		}
		return jsonResult(out), nil, nil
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
}
