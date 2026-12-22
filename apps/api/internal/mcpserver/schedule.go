package mcpserver

import (
	"context"

	"github.com/google/uuid"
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
		rows := make([]scheduleRow, 0, len(found))
		for _, it := range found {
			rows = append(rows, scheduleRow{
				ID: it.ID, Kind: it.Kind, Title: it.Title, Date: it.Date, Start: it.Start, End: it.End, AllDay: it.AllDay,
				DueTime: it.DueTime, Done: it.Done, Priority: it.Priority, Location: it.Location, Repeat: it.Repeat,
			})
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
		return changed(res, nil, map[string]any{"done": nil, "due_date": nil}), nil
	})
}

type scheduleRow struct {
	ID       uuid.UUID `json:"id"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	Date     string    `json:"date,omitempty"`
	Start    string    `json:"start,omitempty"`
	End      string    `json:"end,omitempty"`
	AllDay   bool      `json:"all_day,omitempty"`
	DueTime  string    `json:"due_time,omitempty"`
	Done     bool      `json:"done,omitempty"`
	Priority string    `json:"priority,omitempty"`
	Location string    `json:"location,omitempty"`
	Repeat   string    `json:"repeat,omitempty"`
}
