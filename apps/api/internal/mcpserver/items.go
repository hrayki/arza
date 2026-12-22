package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func registerItems(s *mcp.Server, svc *service.Service) {
	type describeTypesIn struct {
		Types []string `json:"types,omitempty" jsonschema:"Optional subset of type names to inspect (omit to list all types)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "describe_types",
		Description: "Inspect the schema (property keys, value kinds, enum options, and parent rules) for Arza item types.",
		Annotations: reads,
	}, func(ctx context.Context, in describeTypesIn) (any, error) {
		if len(in.Types) == 0 {
			return domain.Types(), nil
		}
		out := make([]*domain.EntityType, 0, len(in.Types))
		for _, name := range in.Types {
			t, err := domain.LookupType(name)
			if err != nil {
				return nil, err
			}
			out = append(out, t)
		}
		return out, nil
	})

	type searchIn struct {
		Query  string   `json:"query" jsonschema:"Words to search for across titles, people, series, notes, and indexed documents"`
		Types  []string `json:"types,omitempty" jsonschema:"Optional list of item types to filter by (e.g. note, file, movie, book, game, task)"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Maximum results (default 30, at most 100)"`
		Detail bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "search",
		Description: "Search across your Arza library (notes, schedule, media, music, and indexed PDF/DOCX/EPUB/text files). Locked files are never returned.",
		Annotations: reads,
	}, func(ctx context.Context, in searchIn) (any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, domain.Invalid("query", "say what to search for, or use list_items to list everything")
		}
		res, err := svc.Search(ctx, in.Query, in.Types, in.Limit)
		if err != nil {
			return nil, err
		}
		return rowsOrDetail(ctx, svc, res, in.Detail)
	})

	type listIn struct {
		Types    []string `json:"types,omitempty" jsonschema:"Item types to list (note, folder, event, task, file, file_folder, movie, show, book, game, podcast, article, episode, album, track, artist, playlist)"`
		ParentID string   `json:"parent_id,omitempty" jsonschema:"Optional folder or parent item UUID"`
		Limit    int      `json:"limit,omitempty" jsonschema:"Maximum items to return (default 200, at most 500)"`
		Offset   int      `json:"offset,omitempty" jsonschema:"Number of items to skip for pagination (default 0)"`
		Detail   bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "list_items",
		Description: "List items in your library by type or parent folder/show, with limit and offset pagination.",
		Annotations: reads,
	}, func(ctx context.Context, in listIn) (any, error) {
		pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
		if err != nil {
			return nil, err
		}
		if pid != nil {
			if _, err := svc.GetEntity(ctx, *pid); errors.Is(err, domain.ErrNotFound) {
				return nil, domain.Invalid("parent_id", "no item with id %s", *pid)
			} else if err != nil {
				return nil, err
			}
		}
		res, err := svc.ListEntities(ctx, store.ListFilter{
			Types: in.Types, ParentID: pid, Limit: in.Limit, Offset: in.Offset,
		})
		if err != nil {
			return nil, err
		}
		return rowsOrDetail(ctx, svc, res, in.Detail)
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "get_item",
		Description: "Get an item's full details, markdown body, typed properties, metadata, linked relations, and backlinks.",
		Annotations: reads,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		e, err := svc.GetEntity(ctx, id)
		if err != nil {
			return nil, err
		}
		rels, err := svc.ListRelations(ctx, id)
		if err != nil {
			return nil, err
		}
		links, err := svc.EntityLinks(ctx, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"item": e, "relations": rels, "linked_items": links.Relations, "backlinks": links.Backlinks}, nil
	})

	type createIn struct {
		Type       string         `json:"type" jsonschema:"Entity type from the library schema"`
		Title      string         `json:"title" jsonschema:"Item title"`
		Body       *string        `json:"body,omitempty" jsonschema:"Optional markdown body"`
		Properties map[string]any `json:"properties,omitempty" jsonschema:"Typed properties for the entity type"`
		ParentID   string         `json:"parent_id,omitempty" jsonschema:"Optional parent folder, task, or show UUID"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "create_item",
		Description: "Create a new typed item in the library (note, folder, event, task, movie, show, book, game, podcast, article, series, playlist).",
		Annotations: adds,
	}, func(ctx context.Context, in createIn) (any, error) {
		pid, err := domain.ParseOptionalID("parent_id", in.ParentID)
		if err != nil {
			return nil, err
		}
		e, err := svc.CreateEntity(ctx, service.CreateEntityInput{
			Type: in.Type, Title: in.Title, Body: in.Body, Properties: in.Properties, ParentID: pid,
		})
		if err != nil {
			return nil, err
		}
		return brief(e), nil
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
	add(s, svc, &mcp.Tool{
		Name:        "update_item",
		Description: "Update an existing item's title, full body, typed properties, or folder, or the title and properties of several items at once.",
		Annotations: replaces,
	}, func(ctx context.Context, in updateIn) (any, error) {
		if len(in.Items) > 0 {
			if in.ID != "" || in.Title != nil || in.Body != nil || len(in.Properties) > 0 || in.MoveTo != "" || in.ClearParent {
				return nil, domain.Invalid("items", "give each item its own title and properties; nothing else goes beside items")
			}
			return eachOf(in.Items, func(it updateEachIn) (any, bool) {
				e, err := updateOne(ctx, svc, it.ID, service.UpdateEntityInput{Title: it.Title, Properties: it.Properties})
				if err != nil {
					_, why := svc.Explain(ctx, "update_item", err)
					return map[string]any{"id": it.ID, "error": why}, true
				}
				return changed(e, it.Title, it.Properties), false
			}), nil
		}
		moveTo, err := domain.ParseOptionalID("move_to", in.MoveTo)
		if err != nil {
			return nil, err
		}
		if moveTo != nil && in.ClearParent {
			return nil, domain.Invalid("move_to", "give either move_to or clear_parent, not both")
		}
		e, err := updateOne(ctx, svc, in.ID, service.UpdateEntityInput{
			Title: in.Title, Body: in.Body, Properties: in.Properties, MoveTo: moveTo, ClearParent: in.ClearParent,
		})
		if err != nil {
			return nil, err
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
		return out, nil
	})

	type editBodyIn struct {
		ID         string `json:"id" jsonschema:"Item UUID"`
		Mode       string `json:"mode,omitempty" jsonschema:"Edit mode: replace (default), append, prepend, or (text files only) overwrite"`
		OldText    string `json:"old_text,omitempty" jsonschema:"Exact substring to replace (required for replace mode)"`
		NewText    string `json:"new_text" jsonschema:"Replacement text, or text to append/prepend"`
		ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"In replace mode, replace every occurrence instead of requiring a single unique match"`
		Version    *int   `json:"version,omitempty" jsonschema:"Version from get_item or read_file; refuses the edit if it changed since (required to overwrite)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "edit_body",
		Description: "Make a targeted replace, append, or prepend edit to an item's Markdown body, or to a text file's content, without rewriting all of it.",
		Annotations: rewrites,
	}, func(ctx context.Context, in editBodyIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		e, err := svc.EditText(ctx, id, service.FileEditInput{
			Mode: in.Mode, OldText: in.OldText, NewText: in.NewText, ReplaceAll: in.ReplaceAll, Version: in.Version,
		})
		if err != nil {
			return nil, err
		}
		if e.Type == "file" {
			out := fileBrief(e)
			out.Version = e.Version
			return out, nil
		}
		out := brief(e)
		if e.Body != nil {
			n := len([]rune(*e.Body))
			out.BodyChars = &n
		}
		return out, nil
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "delete_item",
		Description: "Move an item to the trash. Can be undone via undo_activity or restore_entity.",
		Annotations: replaces,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		if err := svc.DeleteEntity(ctx, id); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": id}, nil
	})

	type linkIn struct {
		SourceID string `json:"source_id" jsonschema:"Source item UUID (e.g. a file)"`
		TargetID string `json:"target_id" jsonschema:"Target item UUID (e.g. a book or game)"`
		Label    string `json:"label,omitempty" jsonschema:"Optional label"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "link_items",
		Description: "Link two library items together (for example, attaching an EPUB file to a book or a mod archive to a game).",
		Annotations: addsOnce,
	}, func(ctx context.Context, in linkIn) (any, error) {
		src, err := domain.ParseID("source_id", in.SourceID)
		if err != nil {
			return nil, err
		}
		dst, err := domain.ParseID("target_id", in.TargetID)
		if err != nil {
			return nil, err
		}
		if err := svc.LinkEntities(ctx, src, dst, domain.RelationAttachedTo, in.Label); err != nil {
			return nil, err
		}
		return map[string]any{"linked": true}, nil
	})

	type unlinkIn struct {
		SourceID string `json:"source_id" jsonschema:"Source item UUID"`
		TargetID string `json:"target_id" jsonschema:"Target item UUID"`
		Type     string `json:"type,omitempty" jsonschema:"Relation type (defaults to attached_to)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "unlink_items",
		Description: "Remove a link between two library items.",
		Annotations: replaces,
	}, func(ctx context.Context, in unlinkIn) (any, error) {
		src, err := domain.ParseID("source_id", in.SourceID)
		if err != nil {
			return nil, err
		}
		dst, err := domain.ParseID("target_id", in.TargetID)
		if err != nil {
			return nil, err
		}
		removed, err := svc.UnlinkEntities(ctx, src, dst, in.Type)
		if err != nil {
			return nil, err
		}
		if !removed {
			return nil, domain.Invalid("", "there is no such link from source_id to target_id")
		}
		return map[string]any{"unlinked": true}, nil
	})
}

func updateOne(ctx context.Context, svc *service.Service, rawID string, in service.UpdateEntityInput) (*domain.Entity, error) {
	id, err := domain.ParseID("id", rawID)
	if err != nil {
		return nil, err
	}
	if in.Title == nil && in.Body == nil && len(in.Properties) == 0 && in.MoveTo == nil && !in.ClearParent {
		return nil, domain.Invalid("", "there is nothing to change: give a title, properties or something else to set")
	}
	return svc.UpdateEntity(ctx, id, in)
}
