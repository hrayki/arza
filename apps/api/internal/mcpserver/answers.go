package mcpserver

import (
	"context"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func listedItems(ctx context.Context, svc *service.Service, items []domain.EntitySummary, detail bool, offset int, more bool, narrower string) (any, error) {
	if detail {
		return listed(items, offset, more, narrower)
	}
	rows, err := svc.Rows(ctx, items)
	if err != nil {
		return nil, err
	}
	return listed(rows, offset, more, narrower)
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
	Duplicate bool           `json:"duplicate,omitempty"`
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
		out.Changed[k] = clipped(e.Properties[k], 200, 20)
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
