package mcpserver

import (
	"bytes"
	"context"
	"embed"
	"encoding/base64"
	"image"
	"image/jpeg"
	"io"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/image/draw"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/media"
	"github.com/hrayki/arza/apps/api/internal/service"
)

const (
	appsExtension = "io.modelcontextprotocol/ui"
	appMIME       = "text/html;profile=mcp-app"
	pickerURI     = "ui://arza/title-picker"
	seriesURI     = "ui://arza/series-order"
	pickerMetaKey = "arza/picker"
	coverWidth    = 96
)

//go:embed views
var viewFiles embed.FS

var coverDomains = []string{
	"https://covers.openlibrary.org",
	"https://archive.org",
	"https://*.archive.org",
	"https://*.wikimedia.org",
	"https://static.tvmaze.com",
	"https://*.steamstatic.com",
	"https://*.mzstatic.com",
}

func serverCapabilities() *mcp.ServerCapabilities {
	caps := &mcp.ServerCapabilities{}
	caps.AddExtension(appsExtension, nil)
	return caps
}

func showsUI(uri string) mcp.Meta {
	return mcp.Meta{"ui": map[string]any{"resourceUri": uri}, "ui/resourceUri": uri}
}

func rendersApps(req any) bool {
	r, ok := req.(interface {
		ClientCapabilities() *mcp.ClientCapabilities
	})
	if !ok {
		return false
	}
	caps := r.ClientCapabilities()
	if caps == nil {
		return false
	}
	ext, _ := caps.Extensions[appsExtension].(map[string]any)
	switch types := ext["mimeTypes"].(type) {
	case []any:
		return slices.Contains(types, any(appMIME))
	case []string:
		return slices.Contains(types, appMIME)
	}
	return false
}

func appOnly(t *mcp.Tool) bool {
	ui, _ := t.Meta["ui"].(map[string]any)
	vis, _ := ui["visibility"].([]string)
	return len(vis) > 0 && !slices.Contains(vis, "model")
}

func hideAppsFromOtherHosts(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		res, err := next(ctx, method, req)
		if err != nil || rendersApps(req) {
			return res, err
		}
		switch r := res.(type) {
		case *mcp.ListToolsResult:
			r.Tools = slices.DeleteFunc(slices.Clone(r.Tools), appOnly)
		case *mcp.ListResourcesResult:
			r.Resources = slices.DeleteFunc(slices.Clone(r.Resources), func(x *mcp.Resource) bool {
				return strings.HasPrefix(x.URI, "ui://")
			})
		}
		return res, err
	}
}

func viewHTML(name, title string) string {
	read := func(file string) string {
		b, err := viewFiles.ReadFile("views/" + file)
		if err != nil {
			panic(err)
		}
		return string(b)
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>` +
		title + `</title><style>` + read("view.css") + read(name+".css") + `</style></head><body><script>` +
		read("bridge.js") + "\n" + read(name+".js") + `</script></body></html>`
}

func registerApps(s *mcp.Server, svc *service.Service) {
	uiMeta := mcp.Meta{"ui": map[string]any{
		"csp":           map[string]any{"resourceDomains": coverDomains},
		"prefersBorder": false,
	}}
	for _, v := range []struct{ uri, name, title, file, description string }{
		{pickerURI, "title_picker", "Title picker", "picker", "Shows search_catalog results as covers so the user can add titles to their library."},
		{seriesURI, "series_order", "Series order", "series", "Shows a media series' members in order so the user can reorder and relabel them."},
	} {
		html := viewHTML(v.file, v.title)
		s.AddResource(&mcp.Resource{
			URI: v.uri, Name: v.name, Title: v.title, Description: v.description, MIMEType: appMIME, Meta: uiMeta,
		}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
				URI: v.uri, MIMEType: appMIME, Text: html, Meta: uiMeta,
			}}}, nil
		})
	}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "series_members",
		Description: "Read a series' members in order, with small covers, for the series order view.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: boolPtr(false)},
		Meta:        mcp.Meta{"ui": map[string]any{"resourceUri": seriesURI, "visibility": []string{"app"}}},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in struct {
		ID string `json:"id" jsonschema:"Series UUID"`
	}) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		out, err := seriesMembers(ctx, svc, id)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(out), nil, nil
	})

	s.AddReceivingMiddleware(hideAppsFromOtherHosts)
}

func pickerMeta(ctx context.Context, svc *service.Service, results []catalog.Result) mcp.Meta {
	p, _ := domain.PrincipalFrom(ctx)
	kept := map[string]any{}
	for _, r := range results {
		id, found, trashed, err := svc.Store().Q().FindByExternalID(ctx, r.Provider, r.ID)
		if err != nil || !found || trashed {
			continue
		}
		e, err := svc.GetEntity(ctx, id)
		if err != nil {
			continue
		}
		status, _ := e.Properties["status"].(string)
		kept[r.ID] = map[string]any{"id": e.ID, "status": status}
	}
	return mcp.Meta{pickerMetaKey: map[string]any{"can_add": p.CanWrite, "in_library": kept}}
}

type seriesMember struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Year     int       `json:"year,omitempty"`
	By       string    `json:"by,omitempty"`
	Status   string    `json:"status,omitempty"`
	Label    string    `json:"label,omitempty"`
	Position float64   `json:"position"`
	Cover    string    `json:"cover,omitempty"`
}

type seriesView struct {
	ID      uuid.UUID      `json:"id"`
	Title   string         `json:"title"`
	Kind    string         `json:"kind"`
	CanEdit bool           `json:"can_edit"`
	Members []seriesMember `json:"members"`
}

func seriesMembers(ctx context.Context, svc *service.Service, id uuid.UUID) (*seriesView, error) {
	d, err := svc.GetSeries(ctx, id)
	if err != nil {
		return nil, err
	}
	p, _ := domain.PrincipalFrom(ctx)
	items := make([]domain.EntitySummary, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, it.Item)
	}
	rows, err := svc.Rows(ctx, items)
	if err != nil {
		return nil, err
	}
	out := &seriesView{ID: d.Series.ID, Title: d.Series.Title, Kind: d.Kind, CanEdit: p.CanWrite, Members: make([]seriesMember, 0, len(d.Items))}
	for i, it := range d.Items {
		out.Members = append(out.Members, seriesMember{
			ID: it.Item.ID, Title: it.Item.Title, Year: rows[i].Year, By: rows[i].By, Status: rows[i].Status,
			Label: it.Label, Position: it.Position, Cover: coverOf(ctx, svc, it.Item.Metadata),
		})
	}
	return out, nil
}

func coverOf(ctx context.Context, svc *service.Service, md map[string]any) string {
	if poster, ok := md["poster"].(map[string]any); ok {
		if key, _ := poster["s"].(string); media.KeyPattern.MatchString(key) {
			if thumb, err := coverThumb(ctx, svc, key); err == nil {
				return thumb
			}
		}
	}
	if u, _ := md["poster_url"].(string); strings.HasPrefix(u, "https://") {
		return u
	}
	return ""
}

func coverThumb(ctx context.Context, svc *service.Service, key string) (string, error) {
	rc, _, err := svc.Storage().Files().Get(ctx, key)
	if err != nil {
		return "", err
	}
	defer rc.Close()
	src, _, err := image.Decode(io.LimitReader(rc, 4<<20))
	if err != nil {
		return "", err
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return "", io.ErrUnexpectedEOF
	}
	w := min(coverWidth, b.Dx())
	dst := image.NewRGBA(image.Rect(0, 0, w, max(1, b.Dy()*w/b.Dx())))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 72}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}
