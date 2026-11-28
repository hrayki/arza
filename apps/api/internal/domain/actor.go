package domain

import (
	"context"

	"github.com/google/uuid"
)

type ActorKind string

const (
	ActorUser   ActorKind = "user"
	ActorClient ActorKind = "client"
	ActorSystem ActorKind = "system"
)

type Actor struct {
	Kind  ActorKind
	ID    string
	Label string
}

type Principal struct {
	Username  string
	Actor     Actor
	CanWrite  bool
	SessionID uuid.UUID
	TwoFactor bool
	Unlocked  bool
}

func (p Principal) IsAI() bool {
	return p.Actor.Kind == ActorClient
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
