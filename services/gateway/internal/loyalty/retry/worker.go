package retry

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"lab2/gateway/internal/models/entities"
)

type loyaltyChanger interface {
	ChangeLoyalty(context.Context, string, int) error
}

type Worker struct {
	upstream loyaltyChanger
	queue    *Queue
	interval time.Duration
	logger   *slog.Logger
}

func NewWorker(upstream loyaltyChanger, queue *Queue, interval time.Duration, logger *slog.Logger) *Worker {
	return &Worker{upstream: upstream, queue: queue, interval: interval, logger: logger}
}

func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.retryBatch(ctx)
		}
	}
}

func (w *Worker) retryBatch(ctx context.Context) {
	batch := w.queue.takeBatch()
	if len(batch) == 0 {
		return
	}
	defer w.queue.requeue(batch)

	for user, count := range batch {
		for range count {
			if ctx.Err() != nil {
				return
			}
			err := w.upstream.ChangeLoyalty(ctx, user, decrement)
			if errors.Is(err, entities.ErrUpstreamNotSent) {
				return
			}

			// A request that may have reached loyalty cannot safely be replayed.
			batch[user]--
			if err != nil {
				w.logger.ErrorContext(ctx, "pending loyalty decrement failed", "error", err)
			}
		}
		delete(batch, user)
	}
}
