package service

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/service/access"
	"github.com/hrayki/arza/apps/api/internal/store"
)

const sessionRecheck = 10 * time.Second

type bell struct {
	mu   sync.Mutex
	next chan struct{}
}

func (b *bell) wait() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.next == nil {
		b.next = make(chan struct{})
	}
	return b.next
}

func (b *bell) ring() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.next != nil {
		close(b.next)
		b.next = nil
	}
}

func (s *Service) EndStreams() { s.endStreams() }

func (s *Service) Streaming(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.streams, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

func (s *Service) Events(ctx context.Context) (<-chan live.Event, <-chan struct{}, func(), error) {
	who, err := access.Owner(ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	ctx, cancel := s.Streaming(ctx)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		s.waitForSessionEnd(ctx, who.SessionID)
	}()
	events, unsubscribe := s.hub.Subscribe()
	return events, ended, func() {
		cancel()
		unsubscribe()
	}, nil
}

func (s *Service) waitForSessionEnd(ctx context.Context, id uuid.UUID) {
	for {
		changed := s.sessionsChanged.wait()
		left := sessionRecheck
		err := s.library.Server(ctx, func(tx *store.Admin) error {
			session, err := tx.GetSession(ctx, id)
			if err == nil {
				left = time.Until(session.ExpiresAt)
			}
			return err
		})
		if errors.Is(err, domain.ErrNotFound) {
			return
		}
		expiry := time.NewTimer(left)
		select {
		case <-ctx.Done():
			expiry.Stop()
			return
		case <-changed:
			expiry.Stop()
		case <-expiry.C:
		}
	}
}
