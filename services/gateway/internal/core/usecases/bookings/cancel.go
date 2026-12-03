package bookings

import (
	"context"
	"errors"
	"syscall"
	"uuid"

	"github.com/samber/oops"
	"lab2/gateway/internal/models/entities"
	"lab2/platform/observability/metrics"
)

func (s *Service) Cancel(ctx context.Context, id uuid.UUID, user string) (err error) {
	defer metrics.Instrument(metrics.PreInstrument(ctx, s.Cancel), &err)
	if err = validateUser(user); err != nil {
		return err
	}
	row, err := s.reservations.Reservation(ctx, id, user)
	if err != nil {
		return oops.Wrapf(err, "get reservation")
	}
	if row.Status == entities.ReservationCanceled {
		return nil
	}
	if err = s.reservations.CancelReservation(ctx, id, user); err != nil {
		return oops.Wrapf(err, "cancel reservation")
	}
	if err = s.payments.CancelPayment(ctx, row.PaymentUID); err != nil {
		return oops.Wrapf(err, "cancel payment")
	}
	err = s.loyalty.ChangeLoyalty(ctx, user, -1)
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return oops.Wrapf(err, "decrease loyalty")
	}
	s.pendingMu.Lock()
	s.pendingLoyalty[user]++
	s.pendingMu.Unlock()
	return nil
}
