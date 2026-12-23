package mcpserver

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerHistory(s *mcp.Server, svc *service.Service) {
	type listTrashIn struct {
		Types  []domain.Type `json:"types,omitempty"`
		Limit  int           `json:"limit,omitempty" jsonschema:"Default 50, at most 100"`
		Offset int           `json:"offset,omitempty" jsonschema:"Items to skip"`
		Detail bool          `json:"detail,omitempty" jsonschema:"Add all properties and metadata"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "list_trash",
		Description: "List what is in the trash, where items stay for 30 days.",
		Annotations: reads,
	}, func(ctx context.Context, in listTrashIn) (any, error) {
		offset, limit, err := window(in.Offset, in.Limit, 50, 100)
		if err != nil {
			return nil, err
		}
		found, err := svc.ListTrash(ctx, in.Types, limit+1, offset)
		if err != nil {
			return nil, err
		}
		found, more := upTo(found, limit)
		return listedItems(ctx, svc, found, in.Detail, offset, more, ", or narrow it with types")
	})

	addByID(s, svc, &mcp.Tool{
		Name:        "restore_entity",
		Description: "Take an item out of the trash.",
		Annotations: addsOnce,
	}, func(ctx context.Context, id uuid.UUID) (any, error) {
		e, err := svc.RestoreEntity(ctx, id)
		if err != nil {
			return nil, err
		}
		return brief(e), nil
	})

	type actIn struct {
		Limit  int `json:"limit,omitempty" jsonschema:"Default 50, at most 100"`
		Offset int `json:"offset,omitempty" jsonschema:"Entries to skip"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "recent_activity",
		Description: "List changes to the library, newest first, with what was there before and the id undo_activity takes.",
		Annotations: reads,
	}, func(ctx context.Context, in actIn) (any, error) {
		offset, limit, err := window(in.Offset, in.Limit, 50, 100)
		if err != nil {
			return nil, err
		}
		found, err := svc.ListActivity(ctx, domain.ActivityFilter{}, limit+1, offset)
		if err != nil {
			return nil, err
		}
		found, more := upTo(found, limit)
		rows := make([]activityRow, 0, len(found))
		for _, a := range found {
			rows = append(rows, activityRowOf(a))
		}
		return listed(rows, offset, more, "")
	})

	type undoIn struct {
		ID string `json:"id" jsonschema:"id from recent_activity"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "undo_activity",
		Description: "Undo one change from recent_activity. Undoing a creation moves the item to the trash.",
		Annotations: replaces,
	}, func(ctx context.Context, in undoIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.UndoActivity(ctx, id); err != nil {
			return nil, err
		}
		return map[string]any{"undone": id}, nil
	})
}

type activityRow struct {
	ID      uuid.UUID      `json:"id"`
	At      time.Time      `json:"at"`
	By      string         `json:"by"`
	Action  domain.Action  `json:"action"`
	Type    domain.Subject `json:"type,omitempty"`
	Title   any            `json:"title,omitempty"`
	ItemID  *uuid.UUID     `json:"item_id,omitempty"`
	Undone  bool           `json:"undone,omitempty"`
	Changes any            `json:"changes,omitempty"`
}

func activityRowOf(a domain.Activity) activityRow {
	changes := domain.Read[domain.Changes](a.Changes)
	row := activityRow{
		ID: a.ID, At: a.CreatedAt, By: a.ActorLabel, Action: a.Action, ItemID: a.EntityID, Undone: a.UndoneAt != nil,
		Type: changes.Type,
	}
	if a.ActorKind != domain.ActorClient {
		row.By = string(a.ActorKind)
	}
	if changes.Title != "" {
		row.Title = clipped(changes.Title, 100, 1)
	}
	changes.Type, changes.Title = "", ""
	if rest := domain.Fields(changes); len(rest) > 0 {
		row.Changes = clipped(rest, 100, 3)
	}
	return row
}
