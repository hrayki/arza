package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSchedule(s *mcp.Server, svc *service.Service) {
	type scheduleIn struct {
		From string `json:"from,omitempty" jsonschema:"Start date YYYY-MM-DD"`
		To   string `json:"to,omitempty" jsonschema:"End date YYYY-MM-DD"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "list_schedule",
		Description: "List calendar events (including recurrences) and tasks in a date range.",
		Annotations: ro,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in scheduleIn) (*mcp.CallToolResult, any, error) {
		res, err := svc.ListSchedule(ctx, in.From, in.To, "")
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(res), nil, nil
	})

	type completeTaskIn struct {
		ID   string `json:"id" jsonschema:"Task UUID"`
		Done *bool  `json:"done,omitempty" jsonschema:"True to mark done (default true), false to reopen"`
	}
	mcp.AddTool(s, &mcp.Tool{
		Name:        "complete_task",
		Description: "Mark a task completed (or advance a repeating task to its next due date).",
		Annotations: writeSafe,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in completeTaskIn) (*mcp.CallToolResult, any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, nil, err
		}
		done := true
		if in.Done != nil {
			done = *in.Done
		}
		res, err := svc.CompleteTask(ctx, id, done)
		if err != nil {
			return nil, nil, err
		}
		return jsonResult(changed(res, nil, map[string]any{"done": nil, "due_date": nil})), nil, nil
	})
}
