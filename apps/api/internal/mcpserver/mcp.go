package mcpserver

import (
	"bytes"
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
	"github.com/hrayki/arza/apps/api/internal/files"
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
		Capabilities: serverCapabilities(),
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
		Query  string   `json:"query" jsonschema:"Words to search for across titles, people, series, notes, and indexed documents"`
		Types  []string `json:"types,omitempty" jsonschema:"Optional list of item types to filter by (e.g. note, file, movie, book, game, task)"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Maximum results (default 30, at most 100)"`
		Detail bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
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
		return rowsResult(ctx, svc, res, in.Detail)
	})

	type listIn struct {
		Types    []string `json:"types,omitempty" jsonschema:"Item types to list (note, folder, event, task, file, file_folder, movie, show, book, game, podcast, article, episode, album, track, artist, playlist, workout, routine, measurement, health_day, money_account, transaction, budget)"`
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
		Description: "Create a new typed item in the library (note, folder, event, task, movie, show, book, game, podcast, article, series, workout, routine, money_account, transaction, budget, playlist).",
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

	type listTrashIn struct {
		Types  []string `json:"types,omitempty" jsonschema:"Optional item types to filter trash by"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Maximum trashed items to return (default 50, max 200)"`
		Offset int      `json:"offset,omitempty" jsonschema:"Number of items to skip"`
		Detail bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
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
		return rowsResult(ctx, svc, res, in.Detail)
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
		return jsonResult(brief(e)), nil, nil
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
		Offset int    `json:"offset,omitempty" jsonschema:"Byte offset (default 0)"`
		Limit  int    `json:"limit,omitempty" jsonschema:"Bytes to return (default 20000, max 30000)"`
		Rows   string `json:"rows,omitempty" jsonschema:"For a CSV or TSV file: data rows to return as a table, e.g. '1-100' (at most 500)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "read_file",
		Description: "Read text from a stored document file (PDF, DOCX, EPUB, TXT, MD) on demand in chunks, or rows of a CSV or TSV file.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readFileIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		if in.Rows != "" {
			table, err := svc.ReadFileTable(ctx, id, in.Rows)
			if err != nil {
				return nil, nil, err
			}
			return jsonResult(table), nil, nil
		}
		page, err := svc.ReadFileText(ctx, id, in.Offset, in.Limit)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(page), nil, nil
	})

	type createFileIn struct {
		Name     string   `json:"name,omitempty" jsonschema:"Filename including extension (e.g. report.md, table.csv, chart.svg)"`
		Content  string   `json:"content,omitempty" jsonschema:"File contents as UTF-8 text or base64 (max 10 MB decoded)"`
		Encoding string   `json:"encoding,omitempty" jsonschema:"Content encoding: utf8 (default) or base64"`
		Mime     string   `json:"mime,omitempty" jsonschema:"Optional MIME type (detected from filename/content if omitted)"`
		CopyOf   string   `json:"copy_of,omitempty" jsonschema:"Instead of content: file UUID to copy"`
		ZipOf    []string `json:"zip_of,omitempty" jsonschema:"Instead of content: file and folder UUIDs to zip (up to 500 files / 250 MB)"`
		URL      string   `json:"url,omitempty" jsonschema:"Instead of content: an http(s) URL to download (up to 100 MB)"`
		FolderID string   `json:"folder_id,omitempty" jsonschema:"Optional target file_folder UUID"`
		LinkTo   string   `json:"link_to,omitempty" jsonschema:"Optional library item UUID to attach the new file to"`
		Label    string   `json:"label,omitempty" jsonschema:"Optional label for the link_to attachment"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "create_file",
		Description: "Create a new file in the library from UTF-8 text or base64 data (up to 10 MB), a copy of a file, a zip of files and folders, or a URL, optionally placing it in a folder and linking it to an item.",
		Annotations: writeWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createFileIn) (*mcp.CallToolResult, any, error) {
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		linkTo, err := domain.ParseOptionalID("link_to", in.LinkTo)
		if err != nil {
			return nil, nil, err
		}
		copyOf, err := domain.ParseOptionalID("copy_of", in.CopyOf)
		if err != nil {
			return nil, nil, err
		}
		zipOf := make([]uuid.UUID, 0, len(in.ZipOf))
		for _, raw := range in.ZipOf {
			id, err := domain.ParseID("zip_of", raw)
			if err != nil {
				return nil, nil, err
			}
			zipOf = append(zipOf, id)
		}
		e, dup, err := svc.CreateFileFromContent(ctx, service.CreateFileInput{
			Name:     in.Name,
			Content:  in.Content,
			Encoding: in.Encoding,
			Mime:     in.Mime,
			FolderID: folderID,
			LinkTo:   linkTo,
			Label:    in.Label,
			CopyOf:   copyOf,
			ZipOf:    zipOf,
			URL:      in.URL,
		})
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"file": fileBrief(e), "duplicate": dup}), nil, nil
	})

	type fileLinkIn struct {
		ID       string `json:"id,omitempty" jsonschema:"File UUID to download"`
		FolderID string `json:"folder_id,omitempty" jsonschema:"Instead of id: folder UUID to upload into (omit both for the top level)"`
		Name     string `json:"name,omitempty" jsonschema:"Filename for the upload"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "file_link",
		Description: "Get a one-time URL, valid 10 minutes without other credentials, that downloads a file or uploads one (PUT the bytes or POST form field 'file'), to work on files in your own sandbox.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in fileLinkIn) (*mcp.CallToolResult, any, error) {
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		var link *service.FileLinkInfo
		if in.ID != "" {
			if folderID != nil || in.Name != "" {
				return nil, nil, domain.Invalid("id", "give either id, or folder_id and name, not both")
			}
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, nil, err
			}
			link, err = svc.FileDownloadLink(ctx, id)
			if err != nil {
				return nil, nil, err
			}
		} else if link, err = svc.FileUploadLink(ctx, folderID, in.Name); err != nil {
			return nil, nil, err
		}
		return jsonResult(link), nil, nil
	})

	type inspectFileIn struct {
		ID           string `json:"id" jsonschema:"File UUID"`
		IncludeImage *bool  `json:"include_image,omitempty" jsonschema:"For images, include a resized JPEG preview for visual inspection (default true)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "inspect_file",
		Description: "Inspect a library file's metadata, PDF page count, audio tags, ZIP archive listing, and (for images) a resized preview for visual inspection.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in inspectFileIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		includeImg := true
		if in.IncludeImage != nil {
			includeImg = *in.IncludeImage
		}
		info, err := svc.InspectFile(ctx, id, includeImg)
		if err != nil {
			return nil, nil, err
		}
		res := jsonResult(info)
		if len(info.ImagePreview) > 0 {
			res.Content = append(res.Content, &mcp.ImageContent{
				Data:     info.ImagePreview,
				MIMEType: "image/jpeg",
			})
		}
		return res, nil, nil
	})

	type pdfRenderIn struct {
		ID    string `json:"id" jsonschema:"PDF file UUID"`
		Pages string `json:"pages,omitempty" jsonschema:"Page numbers or ranges, e.g. '1-3' or '1,4' (default '1', max 5 pages per call)"`
		DPI   int    `json:"dpi,omitempty" jsonschema:"Render resolution in DPI (72 to 220, default 150)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "pdf_render_pages",
		Description: "Render up to 5 pages of a library PDF as JPEG images for visual inspection (useful for scanned PDFs, tables, diagrams, and receipts).",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pdfRenderIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		rendered, err := svc.RenderPDFPages(ctx, id, in.Pages, in.DPI)
		if err != nil {
			return nil, nil, err
		}
		res := jsonResult(rendered)
		for _, img := range rendered.Images {
			res.Content = append(res.Content, &mcp.ImageContent{
				Data:     img,
				MIMEType: "image/jpeg",
			})
		}
		return res, nil, nil
	})

	type pdfExtractIn struct {
		ID       string `json:"id" jsonschema:"Source PDF file UUID"`
		Pages    string `json:"pages" jsonschema:"Pages or ranges to extract in order, e.g. '2-5' or '1,3,7'"`
		Name     string `json:"name,omitempty" jsonschema:"Output filename (defaults to <source>-pages-<spec>.pdf)"`
		FolderID string `json:"folder_id,omitempty" jsonschema:"Optional target folder UUID (defaults to source file's folder)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "pdf_extract_pages",
		Description: "Extract selected pages from a library PDF into a new PDF file without modifying the original.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pdfExtractIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.ExtractPDFPages(ctx, id, in.Pages, in.Name, folderID)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(fileBrief(e)), nil, nil
	})

	type pdfMergeIn struct {
		IDs      []string `json:"ids" jsonschema:"Ordered list of 2 to 20 library PDF file UUIDs to merge"`
		Name     string   `json:"name" jsonschema:"Output filename (e.g. combined.pdf)"`
		FolderID string   `json:"folder_id,omitempty" jsonschema:"Optional target folder UUID (defaults to first PDF's folder)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "pdf_merge",
		Description: "Merge multiple library PDFs into a new PDF file in the given order without modifying the originals.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in pdfMergeIn) (*mcp.CallToolResult, any, error) {
		ids := make([]uuid.UUID, 0, len(in.IDs))
		for _, raw := range in.IDs {
			id, err := domain.ParseID("ids", raw)
			if err != nil {
				return nil, nil, err
			}
			ids = append(ids, id)
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.MergePDFs(ctx, ids, in.Name, folderID)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(fileBrief(e)), nil, nil
	})

	type imageTransformIn struct {
		ID        string          `json:"id" jsonschema:"Source image file UUID"`
		Format    string          `json:"format,omitempty" jsonschema:"Target format: jpeg, png, or webp"`
		MaxWidth  int             `json:"max_width,omitempty" jsonschema:"Optional maximum width in pixels (preserves aspect ratio)"`
		MaxHeight int             `json:"max_height,omitempty" jsonschema:"Optional maximum height in pixels (preserves aspect ratio)"`
		Rotate    int             `json:"rotate,omitempty" jsonschema:"Clockwise rotation in degrees: 0, 90, 180, or 270"`
		Crop      *files.CropRect `json:"crop,omitempty" jsonschema:"Optional crop rectangle {x, y, width, height} in pixels"`
		Quality   int             `json:"quality,omitempty" jsonschema:"Encoding quality 1-100 for jpeg/webp (default 88)"`
		Name      string          `json:"name,omitempty" jsonschema:"Optional output filename"`
		FolderID  string          `json:"folder_id,omitempty" jsonschema:"Optional target folder UUID (defaults to source file's folder)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "image_transform",
		Description: "Crop, rotate, resize, or convert a library image (including HEIC/HEIF) and save the result as a new file.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in imageTransformIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.TransformImageFile(ctx, id, files.ImageTransformSpec{
			Format:    in.Format,
			MaxWidth:  in.MaxWidth,
			MaxHeight: in.MaxHeight,
			Rotate:    in.Rotate,
			Crop:      in.Crop,
			Quality:   in.Quality,
		}, in.Name, folderID)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(fileBrief(e)), nil, nil
	})

	type archiveExtractIn struct {
		ID        string   `json:"id" jsonschema:"Source .zip file UUID"`
		FolderID  string   `json:"folder_id,omitempty" jsonschema:"Optional parent folder UUID (defaults to archive's folder)"`
		Subfolder string   `json:"subfolder,omitempty" jsonschema:"Name of the new folder to extract into (defaults to archive name)"`
		Paths     []string `json:"paths,omitempty" jsonschema:"Optional list of archive entry paths to extract (omit to extract all)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "archive_extract",
		Description: "Extract a library .zip archive (or selected paths inside it) into a new folder in Files (up to 100 files / 250 MB).",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in archiveExtractIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		res, err := svc.ExtractArchiveFile(ctx, id, folderID, in.Subfolder, in.Paths)
		if err != nil {
			return nil, nil, err
		}
		files := make([]*confirmation, 0, len(res.Files))
		for i := range res.Files {
			files = append(files, fileBrief(&res.Files[i]))
		}
		return jsonResult(map[string]any{"folder_id": res.FolderID, "count": res.Count, "files": files}), nil, nil
	})

	type mediaTransformIn struct {
		ID       string  `json:"id" jsonschema:"Source audio or video file UUID"`
		Format   string  `json:"format" jsonschema:"Target format: mp3, m4a, wav, ogg, mp4, webm, or gif"`
		Start    float64 `json:"start,omitempty" jsonschema:"Optional trim start time in seconds"`
		Duration float64 `json:"duration,omitempty" jsonschema:"Optional clip length in seconds (max 1800)"`
		Name     string  `json:"name,omitempty" jsonschema:"Optional output filename"`
		FolderID string  `json:"folder_id,omitempty" jsonschema:"Optional target folder UUID (defaults to source file's folder)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "media_transform",
		Description: "Trim, convert, or extract audio from a library audio/video file into a new file without modifying the original.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in mediaTransformIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.TransformMediaFile(ctx, id, files.MediaTransformSpec{
			Format:   in.Format,
			Start:    in.Start,
			Duration: in.Duration,
		}, in.Name, folderID)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(fileBrief(e)), nil, nil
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
		return jsonResult(changed(res, nil, map[string]any{"done": nil, "due_date": nil})), nil, nil
	})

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
			out.Meta = pickerMeta(ctx, svc, res)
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
		res, err := svc.UpNext(ctx, true)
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
		Limit int `json:"limit,omitempty" jsonschema:"Number of entries (default 50, at most 200)"`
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
		Name:        "check_update",
		Description: "Check for a newer Arza release, whether this server can install it (or why not), whether apply_update is allowed, and how the last update went.",
		Annotations: roWorld,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		res, err := svc.CheckUpdateForAI(ctx, version)
		if err != nil {
			return nil, nil, err
		}
		out := map[string]any{
			"current_version": res.CurrentVersion, "update_available": res.UpdateAvailable,
			"can_update": res.CanUpdate, "apply_allowed": res.ApplyAllowed,
		}
		for k, v := range map[string]string{"latest_version": res.LatestVersion, "release_url": res.ReleaseURL, "why_not": res.WhyNot, "check_error": res.CheckError} {
			if v != "" {
				out[k] = v
			}
		}
		if res.LastStatus != nil {
			out["last_update"] = res.LastStatus
		}
		return jsonResult(out), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "apply_update",
		Description: "Install the newer release check_update found and restart the server, if the owner allows it (apply_allowed).",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: boolPtr(true), OpenWorldHint: boolPtr(true)},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		info, err := svc.ApplyUpdate(ctx, version)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{
			"started": true, "from": version, "to": info.LatestVersion,
			"note": "The server is restarting into the new version, so this connection will drop. Call check_update in a minute or two to see how it went.",
		}), nil, nil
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

	registerApps(s, svc)
	return s
}

func jsonResult(v any) *mcp.CallToolResult {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprint(v)}},
		}
	}
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: strings.TrimSuffix(b.String(), "\n")}},
	}
}

func rowsResult(ctx context.Context, svc *service.Service, items []domain.EntitySummary, detail bool) (*mcp.CallToolResult, any, error) {
	if detail {
		return jsonResult(items), nil, nil
	}
	rows, err := svc.Rows(ctx, items)
	if err != nil {
		return nil, nil, err
	}
	return jsonResult(rows), nil, nil
}

type confirmation struct {
	ID        uuid.UUID      `json:"id"`
	Type      string         `json:"type"`
	Title     string         `json:"title"`
	Changed   map[string]any `json:"changed,omitempty"`
	BodyChars *int           `json:"body_chars,omitempty"`
	ParentID  *uuid.UUID     `json:"parent_id,omitempty"`
	Mime      any            `json:"mime,omitempty"`
	Size      any            `json:"size,omitempty"`
	Year      any            `json:"year,omitempty"`
	Pages     any            `json:"pages,omitempty"`
	Version   int            `json:"version,omitempty"`
}

func brief(e *domain.Entity) *confirmation {
	return &confirmation{ID: e.ID, Type: e.Type, Title: e.Title}
}

func fileBrief(e *domain.Entity) *confirmation {
	out := brief(e)
	out.ParentID, out.Mime, out.Size = e.ParentID, e.Metadata["mime"], e.Metadata["size"]
	return out
}

func changed(e *domain.Entity, title *string, props map[string]any) *confirmation {
	out := brief(e)
	if len(props) == 0 && title == nil {
		return out
	}
	out.Changed = map[string]any{}
	if title != nil {
		out.Changed["title"] = e.Title
	}
	for k := range props {
		out.Changed[k] = e.Properties[k]
	}
	return out
}

func summaryBrief(it domain.EntitySummary) map[string]any {
	out := map[string]any{"id": it.ID, "type": it.Type, "title": it.Title}
	if st, _ := it.Properties["status"].(string); st != "" {
		out["status"] = st
	}
	return out
}

func episodeBrief(ep domain.EntitySummary) map[string]any {
	out := map[string]any{"id": ep.ID, "title": ep.Title, "season": ep.Properties["season"], "number": ep.Properties["number"]}
	if aired, _ := ep.Metadata["aired"].(string); aired != "" {
		out["aired"] = aired
	}
	return out
}
