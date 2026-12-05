package bookings

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"go.uber.org/mock/gomock"
	"lab2/gateway/internal/loyalty/retry"
	model "lab2/gateway/internal/models/entities"
)

func TestCancel(t *testing.T) {
	t.Parallel()
	id, paymentID := uuid.New(), uuid.New()
	ctrl := gomock.NewController(t)
	reservations := NewMockReservations(ctrl)
	payments := NewMockPayments(ctrl)
	loyalty := NewMockLoyalty(ctrl)
	gomock.InOrder(
		reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
			ReservationUID: id, PaymentUID: paymentID, Status: model.ReservationPaid,
		}, nil),
		reservations.EXPECT().CancelReservation(gomock.Any(), id, testUser).Return(nil),
		payments.EXPECT().CancelPayment(gomock.Any(), paymentID).Return(nil),
		loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, -1).Return(nil),
	)
	if err := New(reservations, payments, loyalty, 4).Cancel(t.Context(), id, testUser); err != nil {
		t.Fatal(err)
	}
}

func TestCancelAlreadyCanceled(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	ctrl := gomock.NewController(t)
	reservations := NewMockReservations(ctrl)
	reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
		ReservationUID: id, Status: model.ReservationCanceled,
	}, nil)
	service := New(reservations, NewMockPayments(ctrl), NewMockLoyalty(ctrl), 4)
	if err := service.Cancel(t.Context(), id, testUser); err != nil {
		t.Fatal(err)
	}
}

func TestCancelStopsAtFailure(t *testing.T) {
	t.Parallel()
	id, paymentID := uuid.New(), uuid.New()
	cause := errors.New("dependency unavailable")
	for _, tc := range []struct {
		name   string
		expect func(*MockReservations, *MockPayments, *MockLoyalty)
	}{
		{
			name: "reservation lookup fails",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
						ReservationUID: id, PaymentUID: paymentID, Status: model.ReservationPaid,
					}, cause),
				)
			},
		},
		{
			name: "reservation cancellation fails",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
						ReservationUID: id, PaymentUID: paymentID, Status: model.ReservationPaid,
					}, nil),
					reservations.EXPECT().CancelReservation(gomock.Any(), id, testUser).Return(cause),
				)
			},
		},
		{
			name: "payment cancellation fails",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
						ReservationUID: id, PaymentUID: paymentID, Status: model.ReservationPaid,
					}, nil),
					reservations.EXPECT().CancelReservation(gomock.Any(), id, testUser).Return(nil),
					payments.EXPECT().CancelPayment(gomock.Any(), paymentID).Return(cause),
				)
			},
		},
		{
			name: "loyalty decrement fails",
			expect: func(reservations *MockReservations, payments *MockPayments, loyalty *MockLoyalty) {
				gomock.InOrder(
					reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
						ReservationUID: id, PaymentUID: paymentID, Status: model.ReservationPaid,
					}, nil),
					reservations.EXPECT().CancelReservation(gomock.Any(), id, testUser).Return(nil),
					payments.EXPECT().CancelPayment(gomock.Any(), paymentID).Return(nil),
					loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, -1).Return(cause),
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
			err := New(reservations, payments, loyalty, 4).Cancel(t.Context(), id, testUser)
			if !errors.Is(err, cause) {
				t.Fatalf("error = %v, want cause %v", err, cause)
			}
		})
	}
}

func TestCancelRejectsBlankUser(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	service := New(NewMockReservations(ctrl), NewMockPayments(ctrl), NewMockLoyalty(ctrl), 4)
	if err := service.Cancel(t.Context(), uuid.New(), " "); !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("error = %v, want invalid input", err)
	}
}

func TestCancelReconcilesLoyaltyAfterRecovery(t *testing.T) {
	t.Parallel()
	id, paymentID := uuid.New(), uuid.New()
	ctrl := gomock.NewController(t)
	reservations := NewMockReservations(ctrl)
	payments := NewMockPayments(ctrl)
	loyalty := NewMockLoyalty(ctrl)
	dialTimeout := errors.Join(model.ErrUpstreamTimeout, model.ErrUpstreamNotSent)
	refused := errors.Join(model.ErrUpstreamUnavailable, model.ErrUpstreamNotSent)
	want := model.Loyalty{Status: model.LoyaltyGold, Discount: 10, ReservationCount: 25}
	applied := make(chan struct{})
	gomock.InOrder(
		reservations.EXPECT().Reservation(gomock.Any(), id, testUser).Return(model.InternalReservation{
			ReservationUID: id, PaymentUID: paymentID, Status: model.ReservationPaid,
		}, nil),
		reservations.EXPECT().CancelReservation(gomock.Any(), id, testUser).Return(nil),
		payments.EXPECT().CancelPayment(gomock.Any(), paymentID).Return(nil),
		loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, -1).Return(dialTimeout),
		loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, -1).Return(refused),
		loyalty.EXPECT().ChangeLoyalty(gomock.Any(), testUser, -1).
			DoAndReturn(func(context.Context, string, int) error {
				close(applied)
				return nil
			}),
		loyalty.EXPECT().Loyalty(gomock.Any(), testUser).Return(want, nil).Times(2),
	)
	queue := retry.NewQueue()
	client := retry.New(loyalty, queue)
	worker := retry.NewWorker(loyalty, queue, time.Millisecond, slog.Default())
	service := New(reservations, payments, client, 4)
	if err := service.Cancel(t.Context(), id, testUser); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	select {
	case <-applied:
	case <-time.After(time.Second):
		t.Fatal("loyalty decrement was not retried in the background")
	}
	for range 2 {
		if got, err := service.Loyalty(t.Context(), testUser); err != nil || got != want {
			t.Fatalf("loyalty after recovery = %+v, %v; want %+v", got, err, want)
		}
	}
}
