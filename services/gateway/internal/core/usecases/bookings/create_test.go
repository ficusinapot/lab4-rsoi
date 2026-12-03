package bookings

import (
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	model "lab2/gateway/internal/models/entities"

	"go.uber.org/mock/gomock"
)

const testUser = "user"

func TestCreate(t *testing.T) {
	t.Parallel()
	hotelID, paymentID, reservationID := uuid.New(), uuid.New(), uuid.New()
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 3)
	input := model.CreateRequest{HotelUID: hotelID, StartDate: start, EndDate: end}
	payment := model.InternalPayment{
		PaymentUID: paymentID,
		Status:     model.PaymentPaid, Price: 281,
	}
	reservation := model.InternalReservation{
		ReservationUID: reservationID,
		HotelUID:       hotelID,
		PaymentUID:     paymentID,
		StartDate:      start,
		EndDate:        end,
		Status:         model.ReservationPaid,
	}
	ctrl := gomock.NewController(t)
	reservations := NewMockReservations(ctrl)
	payments := NewMockPayments(ctrl)
	loyalty := NewMockLoyalty(ctrl)
	gomock.InOrder(
		reservations.EXPECT().Hotel(gomock.Any(), hotelID).Return(model.Hotel{Price: 101}, nil),
		loyalty.EXPECT().Loyalty(gomock.Any(), testUser).Return(model.Loyalty{Discount: 7}, nil),
		payments.EXPECT().CreatePayment(gomock.Any(), 281).Return(payment, nil),
		reservations.EXPECT().CreateReservation(gomock.Any(), testUser, model.InternalCreate{
			HotelUID:   hotelID,
			PaymentUID: paymentID,
			StartDate:  start,
			EndDate:    end,
		}).Return(reservation, nil),
		loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, 1).Return(nil),
	)
	got, err := New(reservations, payments, loyalty, 4).Create(t.Context(), testUser, input)
	if err != nil {
		t.Fatal(err)
	}
	want := model.Created{
		ReservationUID: reservationID,
		HotelUID:       hotelID,
		StartDate:      start,
		EndDate:        end,
		Status:         model.ReservationPaid,
		Discount:       7,
		Payment:        payment.Payment,
	}
	if got != want {
		t.Fatalf("created reservation = %+v, want %+v", got, want)
	}
}

func TestCreateStopsAtFailure(t *testing.T) {
	t.Parallel()
	hotelID, paymentID := uuid.New(), uuid.New()
	start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 3)
	cause := errors.New("dependency unavailable")
	for _, tc := range []struct {
		name   string
		expect func(*MockReservations, *MockPayments, *MockLoyalty)
	}{
		{
			name: "hotel unavailable",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Hotel(gomock.Any(), hotelID).Return(model.Hotel{Price: 10000}, cause),
				)
			},
		},
		{
			name: "loyalty unavailable",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Hotel(gomock.Any(), hotelID).Return(model.Hotel{Price: 10000}, nil),
					loyalty.EXPECT().Loyalty(gomock.Any(), testUser).Return(model.Loyalty{Discount: 5}, cause),
				)
			},
		},
		{
			name: "payment unavailable",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Hotel(gomock.Any(), hotelID).Return(model.Hotel{Price: 10000}, nil),
					loyalty.EXPECT().Loyalty(gomock.Any(), testUser).Return(model.Loyalty{Discount: 5}, nil),
					payments.EXPECT().CreatePayment(gomock.Any(), 28500).Return(model.InternalPayment{PaymentUID: paymentID}, cause),
				)
			},
		},
		{
			name: "reservation unavailable",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Hotel(gomock.Any(), hotelID).Return(model.Hotel{Price: 10000}, nil),
					loyalty.EXPECT().Loyalty(gomock.Any(), testUser).Return(model.Loyalty{Discount: 5}, nil),
					payments.EXPECT().CreatePayment(gomock.Any(), 28500).Return(model.InternalPayment{PaymentUID: paymentID}, nil),
					reservations.EXPECT().CreateReservation(gomock.Any(), testUser, model.InternalCreate{
						HotelUID: hotelID, PaymentUID: paymentID, StartDate: start, EndDate: end,
					}).Return(model.InternalReservation{}, cause),
				)
			},
		},
		{
			name: "loyalty increment fails",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Hotel(gomock.Any(), hotelID).Return(model.Hotel{Price: 10000}, nil),
					loyalty.EXPECT().Loyalty(gomock.Any(), testUser).Return(model.Loyalty{Discount: 5}, nil),
					payments.EXPECT().CreatePayment(gomock.Any(), 28500).Return(model.InternalPayment{PaymentUID: paymentID}, nil),
					reservations.EXPECT().CreateReservation(gomock.Any(), testUser, model.InternalCreate{
						HotelUID: hotelID, PaymentUID: paymentID, StartDate: start, EndDate: end,
					}).Return(model.InternalReservation{}, nil),
					loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, 1).Return(cause),
				)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			reservations := NewMockReservations(ctrl)
			payments := NewMockPayments(ctrl)
			loyalty := NewMockLoyalty(ctrl)
			tc.expect(reservations, payments, loyalty)
			got, err := New(reservations, payments, loyalty, 4).Create(t.Context(), testUser, model.CreateRequest{
				HotelUID: hotelID, StartDate: start, EndDate: end,
			})
			if !errors.Is(err, cause) {
				t.Fatalf("error = %v, want cause %v", err, cause)
			}
			if got != (model.Created{}) {
				t.Fatalf("created reservation = %+v, want zero value", got)
			}
		})
	}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		user   string
		change func(*model.CreateRequest)
	}{
		{name: "blank user", user: " "},
		{name: "long user", user: strings.Repeat("a", 81)},
		{name: "invalid UTF-8 user", user: "\xff"},
		{name: "missing hotel", user: testUser, change: func(input *model.CreateRequest) {
			input.HotelUID = uuid.Nil()
		}},
		{name: "missing start", user: testUser, change: func(input *model.CreateRequest) {
			input.StartDate = time.Time{}
		}},
		{name: "missing end", user: testUser, change: func(input *model.CreateRequest) {
			input.EndDate = time.Time{}
		}},
		{name: "equal dates", user: testUser, change: func(input *model.CreateRequest) {
			input.EndDate = input.StartDate
		}},
		{name: "reversed dates", user: testUser, change: func(input *model.CreateRequest) {
			input.EndDate = input.StartDate.AddDate(0, 0, -1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			start := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
			input := model.CreateRequest{HotelUID: uuid.New(), StartDate: start, EndDate: start.AddDate(0, 0, 3)}
			if tc.change != nil {
				tc.change(&input)
			}
			service := New(NewMockReservations(ctrl), NewMockPayments(ctrl), NewMockLoyalty(ctrl), 4)
			_, err := service.Create(t.Context(), tc.user, input)
			if !errors.Is(err, model.ErrInvalidInput) {
				t.Fatalf("error = %v, want invalid input", err)
			}
		})
	}
}
