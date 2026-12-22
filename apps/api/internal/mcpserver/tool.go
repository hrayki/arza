package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/hrayki/arza/apps/api/internal/catalog"
	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/service"
)

type reply struct {
	data     any
	failed   bool
	jpegs    [][]byte
	viewData func() (mcp.Meta, error)
}

var closedSets = map[reflect.Type]*jsonschema.Schema{
	reflect.TypeFor[domain.Type]():   oneOf[domain.Type](),
	reflect.TypeFor[domain.Status](): oneOf[domain.Status](),
	reflect.TypeFor[catalog.Kind]():  oneOf[catalog.Kind](),
	reflect.TypeFor[service.Theme](): oneOf[service.Theme](),
}

func oneOf[T domain.Enum]() *jsonschema.Schema {
	var zero T
	s := &jsonschema.Schema{Type: "string"}
	for _, v := range zero.Values() {
		s.Enum = append(s.Enum, v)
	}
	return s
}

func add[In any](s *mcp.Server, svc *service.Service, tool *mcp.Tool, do func(ctx context.Context, in In) (any, error)) {
	schema, err := jsonschema.For[In](&jsonschema.ForOptions{TypeSchemas: closedSets})
	if err != nil {
		panic(fmt.Sprintf("describe %s: %v", tool.Name, err))
	}
	tool.InputSchema = schema
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		out, err := do(ctx, in)
		if err != nil {
			return nil, nil, plain(ctx, svc, tool.Name, err)
		}
		r, ok := out.(reply)
		if !ok {
			r.data = out
		}
		res, err := encoded(tool, r)
		if err == nil && r.viewData != nil && rendersApps(req) {
			res.Meta, err = r.viewData()
		}
		if err != nil {
			return nil, nil, plain(ctx, svc, tool.Name, err)
		}
		return res, nil, nil
	})
}

func addByID(s *mcp.Server, svc *service.Service, tool *mcp.Tool, do func(ctx context.Context, id uuid.UUID) (any, error)) {
	add(s, svc, tool, func(ctx context.Context, in idIn) (any, error) {
		id, err := domain.ParseID("id", in.ID)
		if err != nil {
			return nil, err
		}
		return do(ctx, id)
	})
}

func plain(ctx context.Context, svc *service.Service, tool string, err error) error {
	_, text := svc.Explain(ctx, tool, err)
	return errors.New(text)
}

func encoded(tool *mcp.Tool, r reply) (*mcp.CallToolResult, error) {
	raw, err := compact(r.data)
	if err != nil {
		return nil, err
	}
	if most := roomFor(tool); len(raw) > most {
		if tool.Annotations.ReadOnlyHint {
			return nil, domain.Invalid("", "the answer is %d KB, and %d KB is the most this tool gives at once; ask for less", len(raw)/1000, most/1000)
		}
		raw = json.RawMessage(`{"done":true,"note":"The change was made. What it made is too long to list here, so look it up with a tool that reads."}`)
	}
	res := &mcp.CallToolResult{IsError: r.failed, Content: []mcp.Content{&mcp.TextContent{Text: string(raw)}}}
	for _, img := range r.jpegs {
		res.Content = append(res.Content, &mcp.ImageContent{Data: img, MIMEType: "image/jpeg"})
	}
	return res, nil
}

func roomFor(tool *mcp.Tool) int {
	if appOnly(tool) {
		return maxForView
	}
	return maxAnswer
}

type batch struct {
	Items  []json.RawMessage `json:"items"`
	Failed int               `json:"failed,omitempty"`
}

func eachOf[T any](items []T, most int, do func(T) (result any, failed bool)) (any, error) {
	if len(items) > most {
		return nil, domain.Invalid("items", "at most %d at once, and this has %d; nothing was changed", most, len(items))
	}
	out := batch{Items: make([]json.RawMessage, 0, len(items))}
	for _, it := range items {
		res, bad := do(it)
		if bad {
			out.Failed++
		}
		row, err := shortened(res, (maxAnswer-envelope)/len(items)-1)
		if err != nil {
			return nil, err
		}
		out.Items = append(out.Items, row)
	}
	return reply{data: out, failed: out.Failed == len(items)}, nil
}
