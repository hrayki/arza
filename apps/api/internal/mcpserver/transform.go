package mcpserver

import (
	"context"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerTransform(s *mcp.Server, svc *service.Service) {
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
}
