package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/hrayki/arza/apps/api/internal/domain"
	"github.com/hrayki/arza/apps/api/internal/live"
	"github.com/hrayki/arza/apps/api/internal/push"
	"github.com/hrayki/arza/apps/api/internal/store"
)

func (s *Service) ListNotifications(ctx context.Context) ([]domain.Notification, error) {
	view, err := s.library.View(ctx)
	if err != nil {
		return nil, err
	}
	return view.ListNotifications(ctx, 50)
}

func (s *Service) MarkNotificationsRead(ctx context.Context, ids []uuid.UUID) error {
	err := s.library.Change(ctx, func(tx *store.Tx) error {
		if len(ids) == 0 {
			return tx.MarkAllNotificationsRead(ctx)
		}
		for _, id := range ids {
			if err := tx.MarkNotificationRead(ctx, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.announce(live.Notifications, uuid.Nil, nil, live.Read)
	s.wakePhones(push.Read)
	return nil
}
