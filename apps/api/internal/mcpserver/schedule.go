package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

func registerSchedule(s *mcp.Server, svc *service.Service) {
	type scheduleIn struct {
		From   string `json:"from,omitempty" jsonschema:"YYYY-MM-DD (default: a week ago)"`
		To     string `json:"to,omitempty" jsonschema:"YYYY-MM-DD (default: five weeks ahead), at most 2 years after from"`
		Offset int    `json:"offset,omitempty" jsonschema:"Entries to skip"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "list_schedule",
		Description: "List events, with every repeat, and tasks in a date range, plus overdue tasks and tasks without a date.",
		Annotations: reads,
	}, func(ctx context.Context, in scheduleIn) (any, error) {
		offset, _, err := window(in.Offset, 0, 0, 0)
		if err != nil {
			return nil, err
		}
		found, err := svc.ListSchedule(ctx, in.From, in.To, "")
		if err != nil {
			return nil, err
		}
		rows := make([]map[string]any, 0, len(found))
		for _, it := range found {
			rows = append(rows, scheduled(it))
		}
		return listed(after(rows, offset), offset, false, ", or narrow it with from and to")
	})

	type completeTaskIn struct {
		ID   string `json:"id"`
		Done *bool  `json:"done,omitempty" jsonschema:"false reopens it (default true)"`
	}
	add(s, svc, &mcp.Tool{
		Name:        "complete_task",
		Description: "Mark a task done (a repeating task moves to its next due date), or reopen it.",
		Annotations: adds,
	}, func(ctx context.Context, in completeTaskIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		done := true
		if in.Done != nil {
			done = *in.Done
		}
		res, err := svc.CompleteTask(ctx, id, done, "")
		if err != nil {
			return nil, err
		}
		task := domain.Read[domain.TaskProperties](res.Properties)
		return confirmed(res, domain.TaskProperties{Done: task.Done, DueDate: task.DueDate}), nil
	})
}

func scheduled(it service.ScheduleItem) map[string]any {
	var row map[string]any
	if it.Item.Type == domain.TypeTask {
		task := domain.Read[domain.TaskProperties](it.Item.Properties)
		row = domain.Fields(domain.TaskProperties{DueTime: task.DueTime, Done: task.Done, Priority: task.Priority, Repeat: task.Repeat})
	} else {
		event := domain.Read[domain.EventProperties](it.Item.Properties)
		row = domain.Fields(domain.EventProperties{AllDay: event.AllDay, Start: it.Start, End: it.End, Location: event.Location, Repeat: event.Repeat})
	}
	row["id"], row["kind"], row["title"] = it.Item.ID, it.Item.Type, it.Item.Title
	if it.Date != "" {
		row["date"] = it.Date
	}
	return row
}
