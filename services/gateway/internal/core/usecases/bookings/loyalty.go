package bookings

import (
	"context"
	"errors"
	"net"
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

// Only retry failures known to have occurred before the decrement was sent.
func loyaltyDialFailed(err error) bool {
	var opErr *net.OpError
	return errors.Is(err, syscall.ECONNREFUSED) || (errors.As(err, &opErr) && opErr.Op == "dial")
}

func (s *Service) applyPendingLoyalty(ctx context.Context, user string) error {
	// ponytail: a single gateway replica holds pending decrements until the next
	// loyalty read for the user. A durable, idempotent queue would survive restarts.
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()

	for s.pendingLoyalty[user] > 0 {
		err := s.loyalty.ChangeLoyalty(ctx, user, -1)
		if loyaltyDialFailed(err) {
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
