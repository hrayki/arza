package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const maxPushToken = 4096

func pushToken(token string) (string, error) {
	t := strings.TrimSpace(token)
	if t == "" {
		return "", domain.Invalid("token", "is required")
	}
	if len(t) > maxPushToken {
		return "", domain.Invalid("token", "is too long")
	}
	return t, nil
}

func (s *Service) RegisterPushDevice(ctx context.Context, token, name string) error {
	who, err := access.Owner(ctx)
	if err != nil {
		return err
	}
	if who.SessionID == uuid.Nil {
		return fmt.Errorf("%w: only a signed-in app can receive wakeups", domain.ErrForbidden)
	}
	t, err := pushToken(token)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 200 {
		return domain.Invalid("name", "is too long")
	}
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.UpsertPushDevice(ctx, t, who.SessionID, name) })
}

func (s *Service) UnregisterPushDevice(ctx context.Context, token string) error {
	if _, err := access.Owner(ctx); err != nil {
		return err
	}
	t, err := pushToken(token)
	if err != nil {
		return err
	}
	return s.library.Owner(ctx, func(tx *store.Admin) error { return tx.DeletePushDevice(ctx, t) })
}

func (s *Service) wakePhones(kind string) {
	if s.push == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		s.sendPush(ctx, kind)
	}()
}

func (s *Service) sendPush(ctx context.Context, kind string) {
	var tokens []string
	err := s.library.Server(ctx, func(tx *store.Admin) (err error) {
		if err := tx.DeleteSignedOutPushDevices(ctx); err != nil {
			return err
		}
		tokens, err = tx.ListPushTokens(ctx)
		return err
	})
	if err != nil {
		s.log.Warn("push: listing devices", "err", err)
		return
	}
	for _, tok := range tokens {
		err := s.push.Send(ctx, tok, kind)
		switch {
		case err == nil:
		case errors.Is(err, push.ErrGone):
			if err := s.library.Server(ctx, func(tx *store.Admin) error { return tx.DeletePushDevice(ctx, tok) }); err != nil {
				s.log.Warn("push: dropping a gone device", "err", err)
			}
		default:
			s.log.Warn("push wake", "kind", kind, "err", err)
		}
	}
}
