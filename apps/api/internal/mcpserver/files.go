package mcpserver

import (
	"context"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerFiles(s *mcp.Server, svc *service.Service) {
	type readFileIn struct {
		ID     string `json:"id" jsonschema:"File UUID"`
		Offset int    `json:"offset,omitempty" jsonschema:"Byte offset (default 0)"`
		Limit  int    `json:"limit,omitempty" jsonschema:"Bytes to return (default 20000, max 30000)"`
		Rows   string `json:"rows,omitempty" jsonschema:"For a CSV or TSV file: data rows to return as a table, e.g. '1-100' (at most 500)"`
	}
	type filePage struct {
		*service.FileTextPage
		Note string `json:"note,omitempty"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "read_file",
		Description: "Read text from a stored document file (PDF, DOCX, EPUB, TXT, MD) on demand in chunks, or rows of a CSV or TSV file.",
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
			return table, nil
		}
		page, err := svc.ReadFileText(ctx, id, in.Offset, in.Limit)
		if err != nil {
			return nil, err
		}
		out := filePage{FileTextPage: page}
		switch {
		case page.Total == 0:
			out.Note = "No text could be read from this file. Look at a scanned PDF with pdf_render_pages, or at anything else with inspect_file."
		case page.Clipped && page.NextOffset == 0:
			out.Note = "This may not be the end: only the first 200,000 bytes of a document's text are kept. Look at later pages of a PDF with pdf_render_pages."
		}
		return out, nil
	})

	type createFileIn struct {
		Name     string   `json:"name,omitempty" jsonschema:"Filename including extension (e.g. report.md, table.csv, chart.svg)"`
		Content  string   `json:"content,omitempty" jsonschema:"File contents as UTF-8 text or base64 (max 10 MB decoded)"`
		Encoding string   `json:"encoding,omitempty" jsonschema:"Content encoding: utf8 (default) or base64"`
		Mime     string   `json:"mime,omitempty" jsonschema:"Optional MIME type (detected from filename/content if omitted)"`
		CopyOf   string   `json:"copy_of,omitempty" jsonschema:"Instead of content: file UUID to copy"`
		ZipOf    []string `json:"zip_of,omitempty" jsonschema:"Instead of content: file and folder UUIDs to zip (up to 500 files / 250 MB)"`
		FolderID string   `json:"folder_id,omitempty" jsonschema:"Optional target file_folder UUID"`
		LinkTo   string   `json:"link_to,omitempty" jsonschema:"Optional library item UUID to attach the new file to"`
		Label    string   `json:"label,omitempty" jsonschema:"Optional label for the link_to attachment"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "create_file",
		Description: "Create a new file in the library from UTF-8 text or base64 data (up to 10 MB), a copy of a file, or a zip of files and folders, optionally placing it in a folder and linking it to an item.",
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
		URL      string `json:"url" jsonschema:"Public http(s) URL"`
		Name     string `json:"name,omitempty" jsonschema:"Filename including extension (taken from the URL if omitted)"`
		FolderID string `json:"folder_id,omitempty" jsonschema:"Optional target file_folder UUID"`
		LinkTo   string `json:"link_to,omitempty" jsonschema:"Optional library item UUID to attach the new file to"`
		Label    string `json:"label,omitempty" jsonschema:"Optional label for the link_to attachment"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "fetch_file",
		Description: "Download a file from a public URL (up to 100 MB) into the library. The user sees the URL in Recent activity.",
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
		Description: "Get a one-time URL, valid 10 minutes without other credentials, that downloads a file, to work on it in your own sandbox.",
		Annotations: adds,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		return svc.FileDownloadLink(ctx, id)
	})

	type uploadLinkIn struct {
		FolderID string `json:"folder_id,omitempty" jsonschema:"Folder UUID to upload into (omit for the top level)"`
		Name     string `json:"name" jsonschema:"Filename including extension"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "upload_link",
		Description: "Get a one-time URL, valid 10 minutes without other credentials, that takes one new file from your own sandbox (PUT the bytes or POST form field 'file').",
		Annotations: adds,
	}, func(ctx context.Context, in uploadLinkIn) (any, error) {
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		return svc.FileUploadLink(ctx, folderID, in.Name)
	})

	type inspectFileIn struct {
		ID           string `json:"id" jsonschema:"File UUID"`
		IncludeImage *bool  `json:"include_image,omitempty" jsonschema:"For images, include a resized JPEG preview for visual inspection (default true)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "inspect_file",
		Description: "Inspect a library file's metadata, PDF page count, audio tags, ZIP archive listing, and (for images) a resized preview for visual inspection.",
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
		info, err := svc.InspectFile(ctx, id, includeImg)
		if err != nil {
			return nil, err
		}
		out := reply{data: info}
		if len(info.ImagePreview) > 0 {
			out.jpegs = [][]byte{info.ImagePreview}
		}
		return out, nil
	})

	type archiveExtractIn struct {
		ID        string   `json:"id" jsonschema:"Source .zip file UUID"`
		FolderID  string   `json:"folder_id,omitempty" jsonschema:"Optional parent folder UUID (defaults to archive's folder)"`
		Subfolder string   `json:"subfolder,omitempty" jsonschema:"Name of the new folder to extract into (defaults to archive name)"`
		Paths     []string `json:"paths,omitempty" jsonschema:"Optional list of archive entry paths to extract (omit to extract all)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "archive_extract",
		Description: "Extract a library .zip archive (or selected paths inside it) into a new folder in Files (up to 100 files / 250 MB).",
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
		out := map[string]any{"folder_id": res.FolderID, "count": res.Count, "files": files}
		if len(res.Skipped) > 0 {
			out["skipped"] = res.Skipped
			out["note"] = "Skipped entries are empty, links, or have a path that points outside the archive."
		}
		return out, nil
	})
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
