//go:build integration

package integration

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"lab2/loyalty/ent/loyalty"
	model "lab2/loyalty/internal/models/entities"
	storage "lab2/loyalty/internal/postgres/repos"
)

func TestLoyaltyRepository(t *testing.T) {
	t.Parallel()
	client, other := databaseClients(t)
	repositories := []*storage.Repository{storage.New(client), storage.New(other)}

	t.Run("new user starts at bronze", func(t *testing.T) {
		t.Parallel()
		item, err := repositories[0].Get(t.Context(), t.Name())
		if err != nil {
			t.Fatal(err)
		}
		want := model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 0}
		if item != want {
			t.Fatalf("loyalty = %+v, want %+v", item, want)
		}
		stored, err := repositories[1].Get(t.Context(), t.Name())
		if err != nil {
			t.Fatal(err)
		}
		if stored != want {
			t.Fatalf("stored = %+v, want %+v", stored, want)
		}
	})

	t.Run("concurrent creation produces one user", func(t *testing.T) {
		t.Parallel()
		var workers sync.WaitGroup
		type result struct {
			item model.Loyalty
			err  error
		}
		results := make(chan result, 20)
		want := model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 0}
		for index := range 20 {
			workers.Go(func() {
				item, err := repositories[index%2].Get(t.Context(), t.Name())
				results <- result{item: item, err: err}
			})
		}
		workers.Wait()
		for range 20 {
			got := <-results
			if got.err != nil {
				t.Fatal(got.err)
			}
			if got.item != want {
				t.Fatalf("concurrent Get = %+v, want %+v", got.item, want)
			}
		}
		count, err := client.Loyalty.Query().Where(loyalty.UsernameEQ(t.Name())).Count(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatalf("user rows = %d, want 1", count)
		}
		item, err := repositories[1].Get(t.Context(), t.Name())
		if err != nil {
			t.Fatal(err)
		}
		if item != want {
			t.Fatalf("loyalty = %+v, want %+v", item, want)
		}
	})

	for _, tc := range []struct {
		name  string
		start int
		delta int
		want  model.Loyalty
	}{
		{
			name: "increase below silver", start: 8, delta: 1,
			want: model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 9},
		},
		{
			name: "increase to silver", start: 9, delta: 1,
			want: model.Loyalty{Status: model.StatusSilver, Discount: 7, ReservationCount: 10},
		},
		{
			name: "increase below gold", start: 18, delta: 1,
			want: model.Loyalty{Status: model.StatusSilver, Discount: 7, ReservationCount: 19},
		},
		{
			name: "increase to gold", start: 19, delta: 1,
			want: model.Loyalty{Status: model.StatusGold, Discount: 10, ReservationCount: 20},
		},
		{
			name: "decrease within gold", start: 21, delta: -1,
			want: model.Loyalty{Status: model.StatusGold, Discount: 10, ReservationCount: 20},
		},
		{
			name: "decrease to silver", start: 20, delta: -1,
			want: model.Loyalty{Status: model.StatusSilver, Discount: 7, ReservationCount: 19},
		},
		{
			name: "decrease within silver", start: 11, delta: -1,
			want: model.Loyalty{Status: model.StatusSilver, Discount: 7, ReservationCount: 10},
		},
		{
			name: "decrease to bronze", start: 10, delta: -1,
			want: model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 9},
		},
		{
			name: "decrease to zero", start: 1, delta: -1,
			want: model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 0},
		},
		{
			name: "count cannot become negative", start: 0, delta: -1,
			want: model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 0},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for range tc.start {
				if _, err := repositories[0].Change(t.Context(), t.Name(), 1); err != nil {
					t.Fatal(err)
				}
			}
			item, err := repositories[1].Change(t.Context(), t.Name(), tc.delta)
			if err != nil {
				t.Fatal(err)
			}
			if item != tc.want {
				t.Fatalf("loyalty = %+v, want %+v", item, tc.want)
			}
			stored, err := repositories[0].Get(t.Context(), t.Name())
			if err != nil {
				t.Fatal(err)
			}
			if stored != tc.want {
				t.Fatalf("stored = %+v, want %+v", stored, tc.want)
			}
		})
	}

	for _, tc := range []struct {
		name  string
		start int
		mixed bool
	}{
		{name: "concurrent increments", start: 0},
		{name: "concurrent increments and decrements", start: 40, mixed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			for range tc.start {
				if _, err := repositories[0].Change(t.Context(), t.Name(), 1); err != nil {
					t.Fatal(err)
				}
			}
			var workers sync.WaitGroup
			results := make(chan error, 40)
			for index := range 40 {
				delta := 1
				if tc.mixed && index%2 == 0 {
					delta = -1
				}
				workers.Go(func() {
					_, err := repositories[index%2].Change(t.Context(), t.Name(), delta)
					results <- err
				})
			}
			workers.Wait()
			for range 40 {
				if err := <-results; err != nil {
					t.Fatal(err)
				}
			}
			item, err := repositories[1].Get(t.Context(), t.Name())
			if err != nil {
				t.Fatal(err)
			}
			want := model.Loyalty{Status: model.StatusGold, Discount: 10, ReservationCount: 40}
			if item != want {
				t.Fatalf("loyalty = %+v, want %+v", item, want)
			}
		})
	}

	t.Run("locked row times out without changing count", func(t *testing.T) {
		t.Parallel()
		if _, err := repositories[0].Change(t.Context(), t.Name(), 1); err != nil {
			t.Fatal(err)
		}
		tx, err := client.Tx(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
				t.Errorf("rollback: %v", err)
			}
		})
		if _, err := tx.Loyalty.Query().Where(loyalty.UsernameEQ(t.Name())).ForUpdate().Only(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancel()
		_, err = repositories[1].Change(ctx, t.Name(), 1)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Change error = %v, want context.DeadlineExceeded", err)
		}
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		item, err := repositories[1].Get(t.Context(), t.Name())
		if err != nil {
			t.Fatal(err)
		}
		want := model.Loyalty{Status: model.StatusBronze, Discount: 5, ReservationCount: 1}
		if item != want {
			t.Fatalf("stored = %+v, want %+v", item, want)
		}
	})
}
