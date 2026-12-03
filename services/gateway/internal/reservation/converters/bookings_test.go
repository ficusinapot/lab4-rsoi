package converters

import (
	"reflect"
	"testing"
	"time"
	"uuid"

	openapi_types "github.com/oapi-codegen/runtime/types"
	"lab2/gateway/internal/clients/contracts"
	"lab2/gateway/internal/models/entities"
)

func TestPageEntity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		stars *int
	}{
		{name: "rated hotel", stars: new(5)},
		{name: "unrated hotel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			id := uuid.New()
			got := PageEntity(contracts.HotelPage{
				Page: 2, PageSize: 10, TotalElements: 11,
				Items: []contracts.Hotel{{
					HotelUid: id, Name: "Hotel", Country: "Россия", City: "Москва",
					Address: "Неглинная ул., 4", Stars: tc.stars, Price: 100,
				}},
			})
			want := entities.Page{
				Page: 2, PageSize: 10, TotalElements: 11,
				Items: []entities.Hotel{{
					HotelUID: id, Name: "Hotel", Country: "Россия", City: "Москва",
					Address: "Неглинная ул., 4", Stars: tc.stars, Price: 100,
				}},
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("page = %+v, want %+v", got, want)
			}
		})
	}
}

func TestPageEntityEmpty(t *testing.T) {
	t.Parallel()
	got := PageEntity(contracts.HotelPage{Page: 1, PageSize: 10})
	if got.Items == nil || len(got.Items) != 0 {
		t.Fatalf("items = %v, want nonnil empty slice", got.Items)
	}
}

func TestReservationEntity(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name           string
		upstreamStatus contracts.ReservationStatus
		wantStatus     entities.ReservationStatus
	}{
		{name: "paid", upstreamStatus: contracts.ReservationStatusPAID, wantStatus: entities.ReservationPaid},
		{name: "canceled", upstreamStatus: contracts.ReservationStatusCANCELED, wantStatus: entities.ReservationCanceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			reservationID, hotelID, paymentID := uuid.New(), uuid.New(), uuid.New()
			start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
			end := start.AddDate(0, 0, 3)
			got := ReservationEntity(contracts.Reservation{
				ReservationUid: reservationID, HotelUid: hotelID, PaymentUid: paymentID, Status: tc.upstreamStatus,
				StartDate: openapi_types.Date{Time: start}, EndDate: openapi_types.Date{Time: end},
			})
			want := entities.InternalReservation{
				ReservationUID: reservationID, HotelUID: hotelID, PaymentUID: paymentID, Status: tc.wantStatus,
				StartDate: start, EndDate: end,
			}
			if got != want {
				t.Fatalf("reservation = %+v, want %+v", got, want)
			}
		})
	}
}

func TestNewCreateRequest(t *testing.T) {
	t.Parallel()
	hotelID, paymentID := uuid.New(), uuid.New()
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 3)
	got := NewCreateRequest(entities.InternalCreate{
		HotelUID: hotelID, PaymentUID: paymentID, StartDate: start, EndDate: end,
	})
	want := contracts.CreateReservation{
		HotelUid: hotelID, PaymentUid: paymentID,
		StartDate: openapi_types.Date{Time: start}, EndDate: openapi_types.Date{Time: end},
	}
	if got != want {
		t.Fatalf("request = %+v, want %+v", got, want)
	}
}
