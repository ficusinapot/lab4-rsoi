package retry

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"lab2/gateway/internal/models/entities"
)

type changeFunc func(context.Context, string, int) error

func (f changeFunc) ChangeLoyalty(ctx context.Context, user string, delta int) error {
	return f(ctx, user, delta)
}

func TestWorkerRequeuesOnlyUnsentDecrements(t *testing.T) {
	t.Parallel()
	queue := NewQueue()
	queue.enqueue("user")
	queue.enqueue("user")

	calls := 0
	upstream := changeFunc(func(_ context.Context, user string, delta int) error {
		t.Helper()
		if user != "user" || delta != decrement {
			t.Fatalf("unexpected decrement: %q, %d", user, delta)
		}
		calls++
		switch calls {
		case 1:
			return entities.ErrUpstreamTimeout
		case 2:
			queue.enqueue(user)
			return entities.ErrUpstreamNotSent
		default:
			return nil
		}
	})

	worker := NewWorker(upstream, queue, time.Second, slog.Default())
	worker.retryBatch(t.Context())
	worker.retryBatch(t.Context())
	worker.retryBatch(t.Context())
	if calls != 4 {
		t.Fatalf("calls = %d, want four attempts including the enqueue during processing", calls)
	}
}
