package httpapi

import (
	"context"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func op(id, route, summary string, description ...string) huma.Operation {
	method, path, _ := strings.Cut(route, " ")
	return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: strings.Join(description, " ")}
}

func longText(op huma.Operation) huma.Operation {
	op.MaxBodyBytes, op.BodyReadTimeout = maxNote, time.Minute
	return op
}

type nothing = struct{}

type out[T any] = struct{ Body T }

type byID = struct {
	ID string `path:"id"`
}

func answer[T any](ctx context.Context, s *Server, v T, err error) (*out[T], error) {
	if err != nil {
		return nil, s.refuse(ctx, err)
	}
	return &out[T]{Body: v}, nil
}

func done(ctx context.Context, s *Server, err error) (*nothing, error) {
	return &nothing{}, s.refuse(ctx, err)
}

func read[T any](s *Server, call func(context.Context) (T, error)) func(context.Context, *nothing) (*out[T], error) {
	return func(ctx context.Context, _ *nothing) (*out[T], error) {
		v, err := call(ctx)
		return answer(ctx, s, v, err)
	}
}

func readOne[T any](s *Server, call func(context.Context, uuid.UUID) (T, error)) func(context.Context, *byID) (*out[T], error) {
	return func(ctx context.Context, in *byID) (*out[T], error) {
		return withID(ctx, s, in.ID, call)
	}
}

func changeOne(s *Server, call func(context.Context, uuid.UUID) error) func(context.Context, *byID) (*nothing, error) {
	return func(ctx context.Context, in *byID) (*nothing, error) {
		id, err := domain.ParseID("id", in.ID)
		if err == nil {
			err = call(ctx, id)
		}
		return done(ctx, s, err)
	}
}

func withID[T any](ctx context.Context, s *Server, raw string, call func(context.Context, uuid.UUID) (T, error)) (*out[T], error) {
	id, err := domain.ParseID("id", raw)
	if err != nil {
		return nil, s.refuse(ctx, err)
	}
	v, err := call(ctx, id)
	return answer(ctx, s, v, err)
}
