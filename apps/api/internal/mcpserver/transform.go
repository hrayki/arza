package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/files"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerTransform(s *mcp.Server, svc *service.Service) {
	type pdfRenderIn struct {
		ID    string `json:"id"`
		Pages string `json:"pages,omitempty" jsonschema:"e.g. 1-3 or 1,4 (default 1)"`
		DPI   int    `json:"dpi,omitempty" jsonschema:"72 to 220 (default 150)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "pdf_render_pages",
		Description: "See up to 5 pages of a PDF as images, for scans, tables and diagrams.",
		Annotations: reads,
	}, func(ctx context.Context, in pdfRenderIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		rendered, err := svc.RenderPDFPages(ctx, id, in.Pages, in.DPI)
		if err != nil {
			return nil, err
		}
		return reply{data: rendered, jpegs: rendered.Images}, nil
	})

	type pdfExtractIn struct {
		ID       string `json:"id"`
		Pages    string `json:"pages" jsonschema:"In the order wanted, e.g. 2-5 or 1,3,7"`
		Name     string `json:"name,omitempty"`
		FolderID string `json:"folder_id,omitempty" jsonschema:"Default: where the source is"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "pdf_extract_pages",
		Description: "Make a new PDF from some pages of a PDF.",
		Annotations: adds,
	}, func(ctx context.Context, in pdfExtractIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		return saved(svc.ExtractPDFPages(ctx, id, in.Pages, in.Name, folderID))
	})

	type pdfMergeIn struct {
		IDs      []string `json:"ids" jsonschema:"PDF file UUIDs"`
		Name     string   `json:"name"`
		FolderID string   `json:"folder_id,omitempty" jsonschema:"Default: where the first PDF is"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "pdf_merge",
		Description: "Join 2 to 20 PDFs, in order, into a new PDF.",
		Annotations: adds,
	}, func(ctx context.Context, in pdfMergeIn) (any, error) {
		ids, err := domain.ParseIDs("ids", in.IDs)
		if err != nil {
			return nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		return saved(svc.MergePDFs(ctx, ids, in.Name, folderID))
	})

	type imageTransformIn struct {
		ID        string          `json:"id"`
		Format    string          `json:"format,omitempty" jsonschema:"jpeg, png or webp"`
		MaxWidth  int             `json:"max_width,omitempty" jsonschema:"Pixels; keeps the proportions"`
		MaxHeight int             `json:"max_height,omitempty" jsonschema:"Pixels; keeps the proportions"`
		Rotate    int             `json:"rotate,omitempty" jsonschema:"Clockwise: 90, 180 or 270"`
		Crop      *files.CropRect `json:"crop,omitempty" jsonschema:"Pixels, taken before rotating and resizing"`
		Quality   int             `json:"quality,omitempty" jsonschema:"1 to 100, for jpeg and webp (default 88)"`
		Name      string          `json:"name,omitempty"`
		FolderID  string          `json:"folder_id,omitempty" jsonschema:"Default: where the source is"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "image_transform",
		Description: "Crop, rotate, resize or convert an image (also HEIC) into a new file.",
		Annotations: adds,
	}, func(ctx context.Context, in imageTransformIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		return saved(svc.TransformImageFile(ctx, id, files.ImageTransformSpec{
			Format:    in.Format,
			MaxWidth:  in.MaxWidth,
			MaxHeight: in.MaxHeight,
			Rotate:    in.Rotate,
			Crop:      in.Crop,
			Quality:   in.Quality,
		}, in.Name, folderID))
	})

	type mediaTransformIn struct {
		ID       string  `json:"id"`
		Format   string  `json:"format" jsonschema:"mp3, m4a, wav, ogg, mp4, webm or gif"`
		Start    float64 `json:"start,omitempty" jsonschema:"Seconds"`
		Duration float64 `json:"duration,omitempty" jsonschema:"Seconds, at most 1800 (default: to the end)"`
		Name     string  `json:"name,omitempty"`
		FolderID string  `json:"folder_id,omitempty" jsonschema:"Default: where the source is"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "media_transform",
		Description: "Trim or convert an audio or video file, or take its sound, into a new file.",
		Annotations: adds,
	}, func(ctx context.Context, in mediaTransformIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		folderID, err := domain.ParseOptionalID("folder_id", in.FolderID)
		if err != nil {
			return nil, err
		}
		return saved(svc.TransformMediaFile(ctx, id, files.MediaTransformSpec{
			Format:   in.Format,
			Start:    in.Start,
			Duration: in.Duration,
		}, in.Name, folderID))
	})
}
