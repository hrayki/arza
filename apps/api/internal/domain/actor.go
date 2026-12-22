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

func (ActorKind) Values() []string { return texts(ActorUser, ActorClient, ActorSystem) }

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
}

var Server = Principal{Actor: Actor{Kind: ActorSystem, ID: "server", Label: "Arza"}, CanWrite: true}

func (p Principal) IsAI() bool {
	return p.Actor.Kind == ActorClient
}

func (p Principal) IsOwner() bool {
	return p.Actor.Kind == ActorUser
}

func (p Principal) SeesLocked() bool {
	return p.Actor.Kind == ActorUser || p.Actor.Kind == ActorSystem
}

type principalKey struct{}

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
