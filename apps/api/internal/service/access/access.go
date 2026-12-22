package access

import (
	"context"
	"database/sql"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/store"
)

type Library struct {
	store *store.Store
}

func New(s *store.Store) *Library {
	return &Library{store: s}
}

func Asker(ctx context.Context) (domain.Principal, error) {
	who, ok := domain.PrincipalFrom(ctx)
	if !ok {
		return domain.Principal{}, domain.ErrUnauthorized
	}
	return who, nil
}

func Writer(ctx context.Context) (domain.Principal, error) {
	who, err := Asker(ctx)
	if err != nil {
		return domain.Principal{}, err
	}
	if !who.CanWrite {
		return domain.Principal{}, domain.ErrForbidden
	}
	return who, nil
}

func Owner(ctx context.Context) (domain.Principal, error) {
	who, err := Asker(ctx)
	if err != nil {
		return domain.Principal{}, err
	}
	if !who.IsOwner() {
		return domain.Principal{}, domain.ErrForbidden
	}
	return who, nil
}

func Console(ctx context.Context) error {
	if _, err := Asker(ctx); err == nil {
		return domain.ErrForbidden
	}
	return nil
}

func AsServer(ctx context.Context) context.Context {
	return domain.WithPrincipal(ctx, domain.Server)
}

func (l *Library) View(ctx context.Context) (*store.Queries, error) {
	who, err := Asker(ctx)
	if err != nil {
		return nil, err
	}
	return l.store.For(who), nil
}

func (l *Library) Change(ctx context.Context, fn func(tx *store.Tx) error) error {
	who, err := Writer(ctx)
	if err != nil {
		return err
	}
	return l.store.Change(ctx, who, fn)
}

func (l *Library) Owner(ctx context.Context, fn func(tx *store.Admin) error) error {
	who, err := Owner(ctx)
	if err != nil {
		return err
	}
	return l.store.Admin(ctx, who, fn)
}

func (l *Library) Frozen(ctx context.Context, read func(*store.Whole) error) error {
	if _, err := Owner(ctx); err != nil {
		return err
	}
	return l.store.Frozen(ctx, read)
}

func (l *Library) Console(ctx context.Context, fn func(tx *store.Admin) error) error {
	if err := Console(ctx); err != nil {
		return err
	}
	return l.Server(ctx, fn)
}

func (l *Library) Server(ctx context.Context, fn func(tx *store.Admin) error) error {
	return l.store.Admin(ctx, domain.Server, fn)
}

func (l *Library) Mark(ctx context.Context) (store.Mark, error) { return l.store.Mark(ctx) }

func (l *Library) ForSnapshot() *sql.DB { return l.store.DB() }
