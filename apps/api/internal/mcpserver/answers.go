package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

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
