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
		Types []string `json:"types,omitempty" jsonschema:"Default: all types"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "describe_types",
		Description: "List item types with their property keys, allowed values and allowed parents.",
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
		Query  string   `json:"query"`
		Types  []string `json:"types,omitempty" jsonschema:"Only these types, e.g. note, file, movie, task"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Default 30, at most 100"`
		Detail bool     `json:"detail,omitempty" jsonschema:"Add all properties and metadata"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "search",
		Description: "Search the whole library: titles, people, series, notes and the text inside documents.",
		Annotations: reads,
	}, func(ctx context.Context, in searchIn) (any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, domain.Invalid("query", "say what to search for, or use list_items to list everything")
		}
		_, limit, err := window(0, in.Limit, 30, 100)
		if err != nil {
			return nil, err
		}
		found, err := svc.Search(ctx, in.Query, in.Types, limit+1)
		if err != nil {
			return nil, err
		}
		found, more := upTo(found, limit)
		return searched(ctx, svc, found, in.Detail, more)
	})

	type listIn struct {
		Types    []string `json:"types,omitempty" jsonschema:"note, folder, event, task, file, file_folder, movie, show, book, game, podcast, article, series, episode, album, track, artist, playlist"`
		ParentID string   `json:"parent_id,omitempty" jsonschema:"Folder or show UUID"`
		Limit    int      `json:"limit,omitempty" jsonschema:"Default 100, at most 200"`
		Offset   int      `json:"offset,omitempty" jsonschema:"Items to skip"`
		Detail   bool     `json:"detail,omitempty" jsonschema:"Add all properties and metadata"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "list_items",
		Description: "List items by type, or by the folder or show they are in, last changed first.",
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
		offset, limit, err := window(in.Offset, in.Limit, 100, 200)
		if err != nil {
			return nil, err
		}
		found, err := svc.ListEntities(ctx, store.ListFilter{Types: in.Types, ParentID: pid, Limit: limit + 1, Offset: offset})
		if err != nil {
			return nil, err
		}
		found, more := upTo(found, limit)
		return listedItems(ctx, svc, found, in.Detail, offset, more, ", or narrow it with types or parent_id")
	})

	type getIn struct {
		ID          string `json:"id"`
		BodyOffset  int    `json:"body_offset,omitempty" jsonschema:"next_body_offset from the last answer, to read on"`
		LinksOffset int    `json:"links_offset,omitempty" jsonschema:"next_links_offset from the last answer, to read on"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "get_item",
		Description: "Get one item: properties, metadata, Markdown body, and links to and from other items (relation mentions: that item's text links here).",
		Annotations: reads,
	}, func(ctx context.Context, in getIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		return wholeItem(ctx, svc, id, in.BodyOffset, in.LinksOffset)
	})

	type createIn struct {
		Type       string         `json:"type" jsonschema:"See describe_types"`
		Title      string         `json:"title"`
		Body       *string        `json:"body,omitempty" jsonschema:"Markdown"`
		Properties map[string]any `json:"properties,omitempty" jsonschema:"See describe_types"`
		ParentID   string         `json:"parent_id,omitempty" jsonschema:"Folder, parent task or show UUID"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "create_item",
		Description: "Create an item. For a movie, show, book, game, podcast or article prefer add_title, which brings the cover, details and episodes.",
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
		ID          string         `json:"id,omitempty"`
		Title       *string        `json:"title,omitempty"`
		Body        *string        `json:"body,omitempty" jsonschema:"Replaces the whole body; to change part of it use edit_body"`
		Properties  map[string]any `json:"properties,omitempty" jsonschema:"Only the keys to change; null clears one"`
		MoveTo      string         `json:"move_to,omitempty" jsonschema:"Folder or parent UUID"`
		ClearParent bool           `json:"clear_parent,omitempty" jsonschema:"Move it out of its folder"`
		Items       []updateEachIn `json:"items,omitempty" jsonschema:"Instead of id: items with their own title and properties; each succeeds or fails on its own"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "update_item",
		Description: "Change an item's title, properties, folder or whole body, or the title and properties of up to 100 items at once.",
		Annotations: replaces,
	}, func(ctx context.Context, in updateIn) (any, error) {
		if len(in.Items) > 0 {
			if in.ID != "" || in.Title != nil || in.Body != nil || len(in.Properties) > 0 || in.MoveTo != "" || in.ClearParent {
				return nil, domain.Invalid("items", "give each item its own title and properties; nothing else goes beside items")
			}
			return eachOf(in.Items, 100, func(it updateEachIn) (any, bool) {
				e, err := updateOne(ctx, svc, it.ID, service.UpdateEntityInput{Title: it.Title, Properties: it.Properties})
				if err != nil {
					_, why := svc.Explain(ctx, "update_item", err)
					return map[string]any{"id": it.ID, "error": why}, true
				}
				return changed(e, it.Title, it.Properties), false
			})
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
		ID         string `json:"id"`
		Mode       string `json:"mode,omitempty" jsonschema:"replace (default), append, prepend, or overwrite (text files only)"`
		OldText    string `json:"old_text,omitempty" jsonschema:"For replace: the exact text to find"`
		NewText    string `json:"new_text"`
		ReplaceAll bool   `json:"replace_all,omitempty" jsonschema:"Replace every match; without it several matches are refused"`
		Version    *int   `json:"version,omitempty" jsonschema:"From get_item or read_file: refuses the edit if it changed since (required to overwrite)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "edit_body",
		Description: "Replace, append or prepend text in an item's Markdown body or in a text file, without sending all of it.",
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
		Description: "Move an item, and everything inside it, to the trash. restore_entity or undo_activity brings it back within 30 days.",
		Annotations: replaces,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		if err := svc.DeleteEntity(ctx, id); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": id}, nil
	})

	type linkIn struct {
		SourceID string `json:"source_id" jsonschema:"e.g. the file"`
		TargetID string `json:"target_id" jsonschema:"e.g. the book"`
		Label    string `json:"label,omitempty"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "link_items",
		Description: "Link one item to another, such as an EPUB file to a book.",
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
		SourceID string `json:"source_id" jsonschema:"The other item when get_item says direction in"`
		TargetID string `json:"target_id" jsonschema:"The other item when get_item says direction out"`
		Type     string `json:"type,omitempty" jsonschema:"The link's relation (default attached_to)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "unlink_items",
		Description: "Remove a link between two items.",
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

func searched(ctx context.Context, svc *service.Service, found []domain.EntitySummary, detail, more bool) (any, error) {
	out, err := listedItems(ctx, svc, found, detail, 0, more, "")
	if l, ok := out.(*listing); ok && l.NextOffset > 0 {
		l.NextOffset, l.Note = 0, "There are more matches: narrow the search with types or more words, or raise limit (at most 100) without detail."
	}
	return out, err
}
