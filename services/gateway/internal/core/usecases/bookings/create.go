package bookings

import (
	"context"
	"uuid"

	"lab2/gateway/internal/models/entities"
	"lab2/platform/observability/metrics"

	"github.com/samber/oops"
)

func (s *Service) Create(
	ctx context.Context,
	user string,
	input entities.CreateRequest,
) (_ entities.Created, err error) {
	defer metrics.Instrument(metrics.PreInstrument(ctx, s.Create), &err)
	if err = validateUser(user); err != nil {
		return entities.Created{}, err
	}
	if input.HotelUID == uuid.Nil() {
		return entities.Created{}, oops.Wrap(entities.ErrInvalidInput)
	}
	nights, err := bookingNights(input)
	if err != nil {
		return entities.Created{}, err
	}
	hotel, err := s.reservations.Hotel(ctx, input.HotelUID)
	if err != nil {
		return entities.Created{}, oops.Wrapf(err, "get hotel")
	}
	loyalty, err := s.Loyalty(ctx, user)
	if err != nil {
		return entities.Created{}, oops.Wrapf(err, "get loyalty")
	}
	price, err := cost(nights, hotel.Price, loyalty.Discount)
	if err != nil {
		return entities.Created{}, err
	}
	payment, err := s.payments.CreatePayment(ctx, price)
	if err != nil {
		return entities.Created{}, oops.Wrapf(err, "create payment")
	}
	row, err := s.reservations.CreateReservation(ctx, user, entities.InternalCreate{
		HotelUID:   input.HotelUID,
		StartDate:  input.StartDate,
		EndDate:    input.EndDate,
		PaymentUID: payment.PaymentUID,
	})
	if err != nil {
		return entities.Created{}, oops.Wrapf(err, "create reservation")
	}
	if err = s.loyalty.ChangeLoyalty(ctx, user, 1); err != nil {
		return entities.Created{}, oops.Wrapf(err, "increase loyalty")
	}
	return entities.Created{
		ReservationUID: row.ReservationUID,
		HotelUID:       row.HotelUID,
		StartDate:      row.StartDate,
		EndDate:        row.EndDate,
		Status:         row.Status,
		Discount:       loyalty.Discount,
		Payment:        payment.Payment,
	}, nil
}
