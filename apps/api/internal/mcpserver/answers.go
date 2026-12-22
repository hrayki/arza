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
	Type      domain.Type    `json:"type"`
	Title     string         `json:"title"`
	Changed   map[string]any `json:"changed,omitempty"`
	BodyChars *int           `json:"body_chars,omitempty"`
	ParentID  *uuid.UUID     `json:"parent_id,omitempty"`
	Mime      string         `json:"mime,omitempty"`
	Size      int64          `json:"size,omitempty"`
	Year      int            `json:"year,omitempty"`
	Pages     int            `json:"pages,omitempty"`
	Version   int            `json:"version,omitempty"`
	Duplicate bool           `json:"duplicate,omitempty"`
}

func brief(e *domain.Entity) *confirmation {
	return &confirmation{ID: e.ID, Type: e.Type, Title: e.Title}
}

func fileBrief(e *domain.Entity) *confirmation {
	out, file := brief(e), domain.Read[domain.FileMetadata](e.Metadata)
	out.ParentID, out.Mime, out.Size = e.ParentID, file.Mime, file.Size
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

func confirmed(e *domain.Entity, properties any) *confirmation {
	out := brief(e)
	out.Changed = domain.Fields(properties)
	return out
}

type episodeRow struct {
	ID     uuid.UUID   `json:"id"`
	Title  string      `json:"title"`
	Season int         `json:"season"`
	Number int         `json:"number"`
	Aired  domain.Date `json:"aired,omitempty"`
}

func episodeBrief(ep domain.EntitySummary) *episodeRow {
	about := domain.Read[domain.EpisodeProperties](ep.Properties)
	return &episodeRow{ID: ep.ID, Title: ep.Title, Season: about.Season, Number: about.Number, Aired: domain.Read[domain.EpisodeMetadata](ep.Metadata).Aired}
}
