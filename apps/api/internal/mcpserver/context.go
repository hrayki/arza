package mcpserver

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerContext(s *mcp.Server, svc *service.Service) {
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
}
