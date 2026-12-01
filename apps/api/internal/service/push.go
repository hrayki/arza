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
	p, err := writer(ctx)
	if err != nil {
		return err
	}
	if p.SessionID == uuid.Nil {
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
	return s.store.Q().UpsertPushDevice(ctx, t, p.SessionID, name)
}

func (s *Service) UnregisterPushDevice(ctx context.Context, token string) error {
	if _, err := writer(ctx); err != nil {
		return err
	}
	t, err := pushToken(token)
	if err != nil {
		return err
	}
	return s.store.Q().DeletePushDevice(ctx, t)
}

func (s *Service) NotifyRead() {
	s.wakePhones(push.Read)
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
	q := s.store.Q()
	if err := q.DeleteSignedOutPushDevices(ctx); err != nil {
		s.log.Warn("push: dropping signed-out devices", "err", err)
	}
	tokens, err := q.ListPushTokens(ctx)
	if err != nil {
		s.log.Warn("push: listing devices", "err", err)
		return
	}
	for _, tok := range tokens {
		err := s.push.Send(ctx, tok, kind)
		switch {
		case err == nil:
		case errors.Is(err, push.ErrGone):
			if err := q.DeletePushDevice(ctx, tok); err != nil {
				s.log.Warn("push: dropping a gone device", "err", err)
			}
		default:
			s.log.Warn("push wake", "kind", kind, "err", err)
		}
	}
}
