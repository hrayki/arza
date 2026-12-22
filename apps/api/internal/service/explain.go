package service

import (
	"context"
	"errors"

	"github.com/hrayki/arza/apps/api/internal/domain"
)

func (s *Service) Explain(ctx context.Context, asked string, err error) (domain.Reason, string) {
	why := domain.ReasonOf(err)
	if why != domain.Unexpected {
		return why, err.Error()
	}
	if !errors.Is(err, context.Canceled) {
		s.log.Error("a request failed", "asked", asked, "err", err)
	}
	return why, "The server ran into a problem. Its log says more."
}
