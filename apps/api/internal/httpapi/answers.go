package httpapi

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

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

func parseIDs(field string, raw []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(raw))
	for _, r := range raw {
		id, err := domain.ParseID(field, r)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func commaList(raw string) []string {
	var list []string
	for part := range strings.SplitSeq(raw, ",") {
		if part = strings.TrimSpace(part); part != "" {
			list = append(list, part)
		}
	}
	return list
}
