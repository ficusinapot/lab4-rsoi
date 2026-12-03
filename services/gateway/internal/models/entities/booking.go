package entities

import (
	"time"
	"uuid"
)

type CreateRequest struct {
	HotelUID  uuid.UUID
	StartDate time.Time
	EndDate   time.Time
}

type InternalCreate struct {
	HotelUID   uuid.UUID
	StartDate  time.Time
	EndDate    time.Time
	PaymentUID uuid.UUID
}

type Created struct {
	ReservationUID uuid.UUID
	HotelUID       uuid.UUID
	StartDate      time.Time
	EndDate        time.Time
	Discount       int
	Status         ReservationStatus
	Payment        Payment
}

type UserInfo struct {
	Reservations []Reservation
	Loyalty      Loyalty
}
