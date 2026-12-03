package bookings

import (
	"context"
	"errors"
	"strings"
	"uuid"

	"lab2/gateway/internal/models/entities"

	"github.com/samber/oops"
)

func (s *Service) Hotels(ctx context.Context, query entities.PageQuery) (entities.Page, error) {
	zeroPage := false
	if query.Page != nil {
		if *query.Page < 0 {
			return entities.Page{}, oops.Wrap(entities.ErrInvalidInput)
		}
		zeroPage = *query.Page == 0
		if zeroPage {
			page := 1
			query.Page = &page
		}
	}
	if query.Size != nil {
		if *query.Size < 1 || *query.Size > 100 {
			return entities.Page{}, oops.Wrap(entities.ErrInvalidInput)
		}
	}
	item, err := s.reservations.Hotels(ctx, query)
	if err != nil {
		return entities.Page{}, oops.Wrapf(err, "list hotels")
	}
	if zeroPage {
		item.Page = 0
	}
	return item, nil
}

func (s *Service) Loyalty(ctx context.Context, user string) (entities.Loyalty, error) {
	if err := validateUser(user); err != nil {
		return entities.Loyalty{}, err
	}
	if err := s.applyPendingLoyalty(ctx, user); err != nil {
		return entities.Loyalty{}, loyaltyReadError(err)
	}
	item, err := s.loyalty.Loyalty(ctx, user)
	return item, loyaltyReadError(err)
}

func (s *Service) enrich(ctx context.Context, item entities.InternalReservation) (entities.Reservation, error) {
	hotel, err := s.reservations.Hotel(ctx, item.HotelUID)
	if err != nil {
		return entities.Reservation{}, oops.Wrapf(err, "get hotel")
	}
	payment, err := s.payments.Payment(ctx, item.PaymentUID)
	if err != nil {
		return entities.Reservation{}, oops.Wrapf(err, "get payment")
	}
	return entities.Reservation{
		ReservationUID: item.ReservationUID,
		StartDate:      item.StartDate,
		EndDate:        item.EndDate,
		Status:         item.Status,
		Hotel: entities.HotelInfo{
			HotelUID:    hotel.HotelUID,
			Name:        hotel.Name,
			Stars:       hotel.Stars,
			FullAddress: strings.Join([]string{hotel.Country, hotel.City, hotel.Address}, ", "),
		},
		Payment: payment,
	}, nil
}

func (s *Service) List(ctx context.Context, user string) ([]entities.Reservation, error) {
	if err := validateUser(user); err != nil {
		return nil, err
	}
	rows, err := s.reservations.Reservations(ctx, user)
	if err != nil {
		return nil, oops.Wrapf(err, "list reservations")
	}
	return s.enrichList(ctx, rows)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID, user string) (entities.Reservation, error) {
	if err := validateUser(user); err != nil {
		return entities.Reservation{}, err
	}
	row, err := s.reservations.Reservation(ctx, id, user)
	if err != nil {
		return entities.Reservation{}, oops.Wrapf(err, "get reservation")
	}
	return s.enrich(ctx, row)
}

func (s *Service) Me(ctx context.Context, user string) (entities.UserInfo, error) {
	items, err := s.List(ctx, user)
	if err != nil {
		return entities.UserInfo{}, err
	}
	loyalty, err := s.Loyalty(ctx, user)
	if err != nil && !errors.Is(err, entities.ErrLoyaltyUnavailable) {
		return entities.UserInfo{}, err
	}
	return entities.UserInfo{Reservations: items, Loyalty: loyalty}, nil
}
