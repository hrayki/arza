package mcpserver

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/service"
)

type pinnedNote struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
	Body  string    `json:"body"`
	Note  string    `json:"note,omitempty"`
}

func pinnedNotes(ctx context.Context, svc *service.Service) ([]pinnedNote, error) {
	notes, err := svc.PinnedNotes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]pinnedNote, 0, len(notes))
	room := maxAnswer - envelope
	for i, n := range notes {
		p := pinnedNote{ID: n.ID, Title: clip(n.Title, 100), Note: "Cut here. Read the whole note with get_item."}
		share := room / (len(notes) - i)
		raw, err := compact(p)
		if err == nil && len(raw) > share {
			p.Title = clip(n.Title, 30)
			raw, err = compact(p)
		}
		if err != nil {
			return nil, err
		}
		whole := ""
		if n.Body != nil {
			whole = strings.TrimSpace(*n.Body)
		}
		part, end := textFrom(whole, 0, share-len(raw))
		if p.Body = part; end == len(whole) {
			p.Note = ""
		}
		if raw, err = compact(p); err != nil {
			return nil, err
		}
		room -= len(raw) + 1
		out = append(out, p)
	}
	return out, nil
}

func registerContext(s *mcp.Server, svc *service.Service) {
	s.AddResource(&mcp.Resource{
		URI:         "arza://context",
		Name:        "context",
		Title:       "Pinned context notes",
		Description: "The user's pinned notes in Arza, intended as standing context for AI assistants.",
		MIMEType:    "text/markdown",
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		notes, err := pinnedNotes(ctx, svc)
		if err != nil {
			return nil, plain(ctx, svc, req.Params.URI, err)
		}
		parts := make([]string, 0, len(notes))
		for _, n := range notes {
			part := "# " + n.Title + "\n"
			for _, text := range []string{n.Body, n.Note} {
				if text != "" {
					part += "\n" + text + "\n"
				}
			}
			parts = append(parts, part)
		}
		if len(parts) == 0 {
			parts = []string{"No pinned notes.\n"}
		}
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, MIMEType: "text/markdown", Text: strings.Join(parts, "\n---\n\n")}},
		}, nil
	})

	add(s, svc, &mcp.Tool{
		Name:        "get_context",
		Description: "Read the notes the user pinned as standing context, the same as the arza://context resource.",
		Annotations: reads,
	}, func(ctx context.Context, _ struct{}) (any, error) {
		notes, err := pinnedNotes(ctx, svc)
		return map[string]any{"items": notes}, err
	})
}
