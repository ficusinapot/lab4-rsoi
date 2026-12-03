package bookings

import (
	"context"
	"errors"
	"syscall"

	"github.com/samber/oops"
	"lab2/gateway/internal/models/entities"
)

func loyaltyReadError(err error) error {
	if errors.Is(err, entities.ErrUpstreamUnavailable) || errors.Is(err, entities.ErrUpstreamTimeout) {
		err = errors.Join(entities.ErrLoyaltyUnavailable, err)
	}
	return oops.Wrapf(err, "get loyalty")
}

func (s *Service) applyPendingLoyalty(ctx context.Context, user string) error {
	// ponytail: a single gateway replica holds pending decrements until the next
	// loyalty read for the user. A durable, idempotent queue would survive restarts.
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	for s.pendingLoyalty[user] > 0 {
		err := s.loyalty.ChangeLoyalty(ctx, user, -1)
		if errors.Is(err, syscall.ECONNREFUSED) {
			return oops.Wrapf(err, "apply pending loyalty decrement")
		}
		// Once a request may have reached loyalty, do not replay it blindly.
		s.pendingLoyalty[user]--
		if s.pendingLoyalty[user] == 0 {
			delete(s.pendingLoyalty, user)
		}
		if err != nil {
			return oops.Wrapf(err, "apply pending loyalty decrement")
		}
	}
	return nil
}
