package service

import (
	"context"

	"github.com/google/uuid"
)

func (s *Service) MarkNotificationsRead(ctx context.Context, ids []uuid.UUID) error {
	if _, err := writer(ctx); err != nil {
		return err
	}
	if len(ids) == 0 {
		if err := s.store.Q().MarkAllNotificationsRead(ctx); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := s.store.Q().MarkNotificationRead(ctx, id); err != nil {
			return err
		}
	}
	s.publish("notification", uuid.Nil, nil, "read")
	s.NotifyRead()
	return nil
}
