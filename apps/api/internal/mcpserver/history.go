package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerHistory(s *mcp.Server, svc *service.Service) {
	type listTrashIn struct {
		Types  []string `json:"types,omitempty" jsonschema:"Optional item types to filter trash by"`
		Limit  int      `json:"limit,omitempty" jsonschema:"Maximum trashed items to return (default 50, max 200)"`
		Offset int      `json:"offset,omitempty" jsonschema:"Number of items to skip"`
		Detail bool     `json:"detail,omitempty" jsonschema:"Return full properties and metadata"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_trash",
		Description: "List items currently in the trash (kept for 30 days before permanent purge). Locked items are never returned.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listTrashIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.ListTrash(ctx, in.Types, in.Limit, in.Offset)
		if err != nil {
			return nil, nil, err
		}
		return rowsResult(ctx, svc, res, in.Detail)
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "restore_entity",
		Description: "Restore a trashed item back into the library.",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		e, err := svc.RestoreEntity(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(brief(e)), nil, nil
	})

	type actIn struct {
		Limit int `json:"limit,omitempty" jsonschema:"Number of entries (default 50, at most 200)"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "recent_activity",
		Description: "View recent changes made in the library by you or AI clients.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in actIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.ListActivity(ctx, nil, "", in.Limit, 0)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	mcp.AddTool(s, &mcp.Tool{
		Name:        "undo_activity",
		Description: "Undo a recent change from recent_activity (can trash a newly created item or revert an edit).",
		Annotations: destructive,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in idIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		if err := svc.UndoActivity(ctx, id); err != nil {
			return nil, nil, err
		}
		return jsonResult(map[string]any{"undone": id}), nil, nil
	})
}
