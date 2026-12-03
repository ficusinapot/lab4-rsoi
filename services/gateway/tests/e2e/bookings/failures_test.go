//go:build e2e

package e2e

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/docker/go-connections/nat"
)

func partialFailures(t *testing.T, s *stack) {
	t.Helper()
	for _, tc := range []struct {
		name            string
		service         string
		create          bool
		wantReservation string
	}{
		{name: "reservation unavailable during cancellation", service: reservationServiceName, wantReservation: paidStatus},
		{name: "payment unavailable during cancellation", service: paymentServiceName, wantReservation: canceledStatus},
		{name: "payment unavailable during creation", service: paymentServiceName, create: true, wantReservation: paidStatus},
	} {
		t.Run(tc.name, func(t *testing.T) {
			user := "failure " + uuid.New().String()
			input := createRequest{HotelUID: hotelUID, StartDate: bookingStartDate, EndDate: bookingEndDate}
			var created createdResult
			request(t, http.MethodPost, s.gateway+"/api/v1/reservations", user, input, &created, http.StatusOK)
			before := reservationCount(t, s, user)
			restore := stopService(t, s, tc.service)
			path := s.gateway + "/api/v1/reservations/" + created.ReservationUID.String()
			if tc.create {
				request(t, http.MethodPost, s.gateway+"/api/v1/reservations", user,
					input, nil, http.StatusBadGateway, http.StatusGatewayTimeout)
			} else {
				request(t, http.MethodDelete, path, user, nil, nil, http.StatusBadGateway, http.StatusGatewayTimeout)
			}
			restore()
			var item reservationResult
			request(t, http.MethodGet, path, user, nil, &item, http.StatusOK)
			if item.Status != tc.wantReservation || item.Payment.Status != paidStatus {
				t.Fatalf("after failure: got %+v, want reservation %s and payment PAID", item, tc.wantReservation)
			}
			if after := reservationCount(t, s, user); after != before {
				t.Fatalf("reservation count: got %d, want %d", after, before)
			}
			loyalty(t, s, user, 1, 5, "BRONZE")
		})
	}
}

func reservationCount(t *testing.T, s *stack, user string) int {
	t.Helper()
	var count int
	query := s.db.QueryRowContext(t.Context(), "SELECT count(*) FROM reservation WHERE username=$1", user)
	if err := query.Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func stopService(t *testing.T, s *stack, name string) func() {
	t.Helper()
	timeout := time.Second
	container := s.containers[name]
	if err := container.Stop(t.Context(), &timeout); err != nil {
		t.Fatal(err)
	}
	restarted := false
	restore := func() {
		if restarted {
			return
		}
		restarted = true
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := container.Start(ctx); err != nil {
			t.Fatal(err)
		}
		// Docker may allocate a new host port when restarting a container.
		host, err := container.Host(ctx)
		if err != nil {
			t.Fatal(err)
		}
		ports := map[string]nat.Port{
			reservationServiceName: "8070/tcp",
			paymentServiceName:     "8060/tcp",
			loyaltyServiceName:     "8050/tcp",
		}
		port, err := container.MappedPort(ctx, ports[name])
		if err != nil {
			t.Fatal(err)
		}
		s.addresses[name] = "http://" + net.JoinHostPort(host, port.Port())
		client := &http.Client{Timeout: time.Second}
		defer client.CloseIdleConnections()
		for ctx.Err() == nil {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.addresses[name]+"/manage/health", http.NoBody)
			if err != nil {
				t.Fatal(err)
			}
			res, err := client.Do(req)
			if err == nil {
				if err := res.Body.Close(); err != nil {
					t.Fatal(err)
				}
				if res.StatusCode == http.StatusOK {
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(ctx.Err())
	}
	t.Cleanup(restore)
	return restore
}
