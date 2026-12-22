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
	add(s, svc, &mcp.Tool{
		Name:        "read_file",
		Description: "Read text from a stored document file (PDF, DOCX, EPUB, TXT, MD) on demand in chunks, or rows of a CSV or TSV file.",
		Annotations: ro,
	}, func(ctx context.Context, in readFileIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		if in.Rows != "" {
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
		return page, nil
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
	add(s, svc, &mcp.Tool{
		Name:        "create_file",
		Description: "Create a new file in the library from UTF-8 text or base64 data (up to 10 MB), a copy of a file, a zip of files and folders, or a URL, optionally placing it in a folder and linking it to an item.",
		Annotations: writeWorld,
	}, func(ctx context.Context, in createFileIn) (any, error) {
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		linkTo, err := domain.ParseOptionalID("link_to", in.LinkTo)
		if err != nil {
			return nil, err
		}
		copyOf, err := domain.ParseOptionalID("copy_of", in.CopyOf)
		if err != nil {
			return nil, err
		}
		zipOf := make([]uuid.UUID, 0, len(in.ZipOf))
		for _, raw := range in.ZipOf {
			id, err := domain.ParseID("zip_of", raw)
			if err != nil {
				return nil, err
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
			return nil, err
		}
		return map[string]any{"file": fileBrief(e), "duplicate": dup}, nil
	})

	type fileLinkIn struct {
		ID       string `json:"id,omitempty" jsonschema:"File UUID to download"`
		FolderID string `json:"folder_id,omitempty" jsonschema:"Instead of id: folder UUID to upload into (omit both for the top level)"`
		Name     string `json:"name,omitempty" jsonschema:"Filename for the upload"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "file_link",
		Description: "Get a one-time URL, valid 10 minutes without other credentials, that downloads a file or uploads one (PUT the bytes or POST form field 'file'), to work on files in your own sandbox.",
		Annotations: writeSafe,
	}, func(ctx context.Context, in fileLinkIn) (any, error) {
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		var link *service.FileLinkInfo
		if in.ID != "" {
			if folderID != nil || in.Name != "" {
				return nil, domain.Invalid("id", "give either id, or folder_id and name, not both")
			}
			id, err := domain.ParseID("id", in.ID)
			if err != nil {
				return nil, err
			}
			link, err = svc.FileDownloadLink(ctx, id)
			if err != nil {
				return nil, err
			}
		} else if link, err = svc.FileUploadLink(ctx, folderID, in.Name); err != nil {
			return nil, err
		}
		return link, nil
	})

	type inspectFileIn struct {
		ID           string `json:"id" jsonschema:"File UUID"`
		IncludeImage *bool  `json:"include_image,omitempty" jsonschema:"For images, include a resized JPEG preview for visual inspection (default true)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "inspect_file",
		Description: "Inspect a library file's metadata, PDF page count, audio tags, ZIP archive listing, and (for images) a resized preview for visual inspection.",
		Annotations: ro,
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
		Annotations: writeSafe,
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
		return map[string]any{"folder_id": res.FolderID, "count": res.Count, "files": files}, nil
	})
}
