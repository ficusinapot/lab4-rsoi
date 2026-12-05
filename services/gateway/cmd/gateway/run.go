package main

import (
	"context"

	"lab2/gateway/internal/core/usecases/bookings"
	"lab2/gateway/internal/httpclient"
	loyaltyrepo "lab2/gateway/internal/loyalty/repos"
	"lab2/gateway/internal/loyalty/retry"
	paymentrepo "lab2/gateway/internal/payment/repos"
	reservationrepo "lab2/gateway/internal/reservation/repos"
	transport "lab2/gateway/internal/rest/bookings"
	systemtransport "lab2/gateway/internal/rest/system"
	"lab2/platform/logging"
	"lab2/platform/observability/metrics"
	"lab2/platform/rest"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/samber/oops"
)

func Run(ctx context.Context, cfg Config) error {
	logger, closeLogs, err := logging.New(cfg.Logging)
	if err != nil {
		return oops.Wrapf(err, "initialize logging")
	}
	defer closeLogs()
	telemetry, err := metrics.New(cfg.Metrics)
	if err != nil {
		return oops.Wrap(err)
	}
	stop, err := telemetry.StartAutometrics(cfg.Metrics)
	if err != nil {
		return oops.Wrap(err)
	}
	defer stop(nil)
	router := chi.NewRouter()
	router.Use(rest.Observability(logger, telemetry))
	router.Use(middleware.Timeout(cfg.HTTP.RequestTimeout))
	client := httpclient.New(cfg.Clients)
	defer client.CloseIdleConnections()
	reservations, err := reservationrepo.New(client, cfg.Clients.ReservationURL)
	if err != nil {
		return oops.Wrap(err)
	}
	payments, err := paymentrepo.New(client, cfg.Clients.PaymentURL)
	if err != nil {
		return oops.Wrap(err)
	}
	loyalty, err := loyaltyrepo.New(client, cfg.Clients.LoyaltyURL)
	if err != nil {
		return oops.Wrap(err)
	}
	loyaltyQueue := retry.NewQueue()
	loyaltyClient := retry.New(loyalty, loyaltyQueue)
	loyaltyWorker := retry.NewWorker(loyalty, loyaltyQueue, cfg.LoyaltyRetryInterval, logger)
	service := bookings.New(reservations, payments, loyaltyClient, cfg.EnrichmentConcurrency)
	transport.Register(router, service, logger, cfg.HTTP)
	if err := systemtransport.Register(router, cfg.HTTP, cfg.OpenAPI, telemetry, cfg.Metrics.Path); err != nil {
		return oops.Wrapf(err, "register service endpoints")
	}
	workerCtx, stopWorker := context.WithCancel(ctx)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		loyaltyWorker.Run(workerCtx)
	}()
	defer func() {
		stopWorker()
		<-workerDone
	}()

	logger.Info("gateway listening", "address", cfg.HTTP.Address)
	return oops.Wrapf(rest.Serve(ctx, cfg.HTTP, router), "run gateway")
}
