package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerFiles(s *mcp.Server, svc *service.Service) {
	type readFileIn struct {
		ID     string `json:"id"`
		Offset int    `json:"offset,omitempty" jsonschema:"next_offset from the last answer, to read on"`
		Limit  int    `json:"limit,omitempty" jsonschema:"Bytes (default 20000)"`
		Rows   string `json:"rows,omitempty" jsonschema:"For CSV and TSV: rows to get, e.g. 1-100 (at most 500)"`
	}
	type filePage struct {
		*service.FileTextPage
		Note string `json:"note,omitempty"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "read_file",
		Description: "Read the text of a stored document (PDF, DOCX, EPUB or plain text) in parts, or rows of a CSV or TSV file.",
		Annotations: reads,
	}, func(ctx context.Context, in readFileIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		if in.Rows != "" {
			if in.Offset != 0 || in.Limit != 0 {
				return nil, domain.Invalid("rows", "give either rows, or offset and limit, not both")
			}
			table, err := svc.ReadFileTable(ctx, id, in.Rows)
			if err != nil {
				return nil, err
			}
			return tablePage(table)
		}
		page, err := svc.ReadFileText(ctx, id, in.Offset, in.Limit)
		if err != nil {
			return nil, err
		}
		part, end := textFrom(page.Text, 0, maxAnswer-envelope)
		if end < len(page.Text) {
			page.NextOffset = page.Offset + end
		}
		page.Text = part
		out := filePage{FileTextPage: page}
		switch {
		case page.NextOffset > 0:
			out.Note = fmt.Sprintf("Cut here, at %d of %d bytes: call again with offset %d for the rest.", page.NextOffset, page.Total, page.NextOffset)
		case page.Total == 0:
			out.Note = "No text could be read from this file. Look at a scanned PDF with pdf_render_pages, or at anything else with inspect_file."
		case page.Clipped:
			out.Note = "This may not be the end: only the first 200,000 bytes of a document's text are kept. Look at later pages of a PDF with pdf_render_pages."
		}
		return out, nil
	})

	type createFileIn struct {
		Name     string   `json:"name,omitempty" jsonschema:"With its extension, e.g. report.md"`
		Content  string   `json:"content,omitempty" jsonschema:"Text or base64, up to 10 MB"`
		Encoding string   `json:"encoding,omitempty" jsonschema:"utf8 (default) or base64"`
		Mime     string   `json:"mime,omitempty" jsonschema:"Default: found from the name and content"`
		CopyOf   string   `json:"copy_of,omitempty" jsonschema:"Instead of content: file UUID"`
		ZipOf    []string `json:"zip_of,omitempty" jsonschema:"Instead of content: file and folder UUIDs (up to 500 files, 250 MB)"`
		FolderID string   `json:"folder_id,omitempty"`
		LinkTo   string   `json:"link_to,omitempty" jsonschema:"UUID of an item to attach the file to"`
		Label    string   `json:"label,omitempty" jsonschema:"Label of that link"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "create_file",
		Description: "Make a file from text or base64, a copy of a file, or a zip of files and folders.",
		Annotations: adds,
	}, func(ctx context.Context, in createFileIn) (any, error) {
		place, err := placeOf(in.FolderID, in.LinkTo, in.Label)
		if err != nil {
			return nil, err
		}
		copyOf, err := domain.ParseOptionalID("copy_of", in.CopyOf)
		if err != nil {
			return nil, err
		}
		zipOf, err := domain.ParseIDs("zip_of", in.ZipOf)
		if err != nil {
			return nil, err
		}
		return saved(svc.CreateFileFromContent(ctx, service.CreateFileInput{
			Name: in.Name, Content: in.Content, Encoding: in.Encoding, Mime: in.Mime, CopyOf: copyOf, ZipOf: zipOf,
			FolderID: place.FolderID, LinkTo: place.LinkTo, Label: place.Label,
		}))
	})

	type fetchFileIn struct {
		URL      string `json:"url"`
		Name     string `json:"name,omitempty" jsonschema:"Default: taken from the URL"`
		FolderID string `json:"folder_id,omitempty"`
		LinkTo   string `json:"link_to,omitempty" jsonschema:"UUID of an item to attach the file to"`
		Label    string `json:"label,omitempty" jsonschema:"Label of that link"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "fetch_file",
		Description: "Download a public http(s) URL (up to 100 MB) into the library. The user sees the URL in Recent activity.",
		Annotations: fetches,
	}, func(ctx context.Context, in fetchFileIn) (any, error) {
		place, err := placeOf(in.FolderID, in.LinkTo, in.Label)
		if err != nil {
			return nil, err
		}
		return saved(svc.FetchFile(ctx, in.URL, in.Name, place))
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "download_link",
		Description: "Get a URL that downloads a file once, within 10 minutes and without signing in, to work on it in your own sandbox.",
		Annotations: adds,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		return svc.FileDownloadLink(ctx, id)
	})

	type uploadLinkIn struct {
		FolderID string `json:"folder_id,omitempty" jsonschema:"Default: the top level"`
		Name     string `json:"name" jsonschema:"With its extension"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "upload_link",
		Description: "Get a URL that takes one new file from your own sandbox, within 10 minutes and without signing in: PUT the bytes, or POST them as form field 'file'.",
		Annotations: adds,
	}, func(ctx context.Context, in uploadLinkIn) (any, error) {
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		return svc.FileUploadLink(ctx, folderID, in.Name)
	})

	type inspectFileIn struct {
		ID           string `json:"id"`
		IncludeImage *bool  `json:"include_image,omitempty" jsonschema:"Show the preview (default true)"`
		Offset       int    `json:"offset,omitempty" jsonschema:"Zip entries to skip"`
	}
	type inspected struct {
		*service.FileInspection
		ArchiveEntries []json.RawMessage `json:"archive_entries,omitempty"`
		ArchiveTotal   int               `json:"archive_total,omitempty"`
		NextOffset     int               `json:"next_offset,omitempty"`
		Note           string            `json:"note,omitempty"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "inspect_file",
		Description: "Get a file's size, dimensions, PDF page count, audio tags or zip contents, and see a preview of an image.",
		Annotations: reads,
	}, func(ctx context.Context, in inspectFileIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		includeImg := true
		if in.IncludeImage != nil {
			includeImg = *in.IncludeImage
		}
		offset, _, err := window(in.Offset, 0, 0, 0)
		if err != nil {
			return nil, err
		}
		info, err := svc.InspectFile(ctx, id, includeImg)
		if err != nil {
			return nil, err
		}
		entries := info.ArchiveEntries
		for name, value := range info.Tags {
			info.Tags[name] = clip(value, 500)
		}
		page := inspected{FileInspection: info, ArchiveTotal: len(entries)}
		if page.ArchiveEntries, err = fitting(after(entries, offset), maxAnswer/2); err != nil {
			return nil, err
		}
		if next := offset + len(page.ArchiveEntries); next < len(entries) {
			page.NextOffset = next
			page.Note = fmt.Sprintf("The archive has %d entries: call again with offset %d for the next ones.", len(entries), next)
		}
		out := reply{data: page}
		if len(info.ImagePreview) > 0 {
			out.jpegs = [][]byte{info.ImagePreview}
		}
		return out, nil
	})

	type archiveExtractIn struct {
		ID        string   `json:"id"`
		FolderID  string   `json:"folder_id,omitempty" jsonschema:"Default: where the zip is"`
		Subfolder string   `json:"subfolder,omitempty" jsonschema:"Name of the new folder (default: the zip's)"`
		Paths     []string `json:"paths,omitempty" jsonschema:"Files and folders inside the zip (default: all)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "archive_extract",
		Description: "Unpack a zip from the library, or some paths in it, into a new folder (up to 100 files, 250 MB).",
		Annotations: adds,
	}, func(ctx context.Context, in archiveExtractIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		res, err := svc.ExtractArchiveFile(ctx, id, folderID, in.Subfolder, in.Paths)
		if err != nil {
			return nil, err
		}
		files := make([]*confirmation, 0, len(res.Files))
		for i := range res.Files {
			files = append(files, fileBrief(&res.Files[i]))
		}
		kept, err := fitting(files, maxAnswer/2)
		if err != nil {
			return nil, err
		}
		out := map[string]any{"folder_id": res.FolderID, "count": res.Count, "files": kept}
		var notes []string
		if len(kept) < len(files) {
			notes = append(notes, "Not every file is listed here: see them with list_items and the folder as parent_id.")
		}
		if len(res.Skipped) > 0 {
			out["skipped"] = clipped(res.Skipped, 200, 20)
			notes = append(notes, "Skipped entries are empty, links, or have a path that points outside the archive.")
		}
		if len(notes) > 0 {
			out["note"] = strings.Join(notes, " ")
		}
		return out, nil
	})
}

func tablePage(table *service.FileTable) (any, error) {
	room := maxAnswer - envelope
	columns, cut, err := cellsOf(table.Columns, room/3)
	if err != nil {
		return nil, err
	}
	var notes []string
	if cut {
		notes = append(notes, "The column names are cut.")
	}
	room -= len(columns)
	rows := make([]json.RawMessage, 0, len(table.Rows))
	for _, cells := range table.Rows {
		row, cut, err := cellsOf(cells, maxAnswer-envelope-len(columns))
		if err != nil {
			return nil, err
		}
		if len(row) > room {
			break
		}
		if cut {
			notes = append(notes, fmt.Sprintf("Row %d is cut: it is too long to show whole, and offset instead of rows reads the text as it is.", table.From+len(rows)))
		}
		room -= len(row) + 1
		rows = append(rows, row)
	}
	out := map[string]any{"rows": rows, "from": table.From, "total_rows": table.TotalRows, "version": table.Version}
	if len(table.Columns) > 0 {
		out["columns"] = columns
	}
	next := table.NextRow
	if len(rows) < len(table.Rows) {
		next = table.From + len(rows)
	}
	if next > 0 {
		out["next_row"] = next
		notes = append(notes, fmt.Sprintf("There is more: ask for rows from %d on.", next))
	}
	if len(notes) > 0 {
		out["note"] = strings.Join(notes, " ")
	}
	return out, nil
}

func cellsOf(cells []string, most int) (raw json.RawMessage, cut bool, err error) {
	raw, err = compact(cells)
	if err != nil || len(raw) <= most {
		return raw, false, err
	}
	for _, longest := range []int{1000, 300, 100, 30, 10} {
		short := make([]string, len(cells))
		for i, cell := range cells {
			short[i] = clip(cell, longest)
		}
		if raw, err = compact(short); err != nil || len(raw) <= most {
			return raw, true, err
		}
	}
	raw, err = shortened(cells, most)
	return raw, true, err
}

func placeOf(folder, linkTo, label string) (service.FilePlace, error) {
	place := service.FilePlace{Label: label}
	var err error
	if place.FolderID, err = domain.ParseOptionalID("folder_id", folder); err != nil {
		return place, err
	}
	place.LinkTo, err = domain.ParseOptionalID("link_to", linkTo)
	return place, err
}

func saved(e *domain.Entity, duplicate bool, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	out := fileBrief(e)
	out.Duplicate = duplicate
	return out, nil
}
