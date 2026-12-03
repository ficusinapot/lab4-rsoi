package bookings

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/rest/bookings/api"
)

func serviceError(ctx context.Context, logger *slog.Logger, err error) (int, api.ErrorResponse) {
	status := http.StatusInternalServerError
	message := "internal server error"
	switch {
	case errors.Is(err, entities.ErrInvalidInput):
		status, message = http.StatusBadRequest, "invalid input"
	case errors.Is(err, entities.ErrNotFound):
		status, message = http.StatusNotFound, http.StatusText(http.StatusNotFound)
	case errors.Is(err, entities.ErrLoyaltyUnavailable):
		status, message = http.StatusServiceUnavailable, entities.ErrLoyaltyUnavailable.Error()
	case errors.Is(err, entities.ErrUpstreamTimeout):
		status, message = http.StatusGatewayTimeout, http.StatusText(http.StatusGatewayTimeout)
	case errors.Is(err, entities.ErrUpstreamUnavailable):
		status, message = http.StatusBadGateway, http.StatusText(http.StatusBadGateway)
	}
	if status >= 500 {
		logger.ErrorContext(ctx, "request failed", "error", err)
	}
	return status, api.ErrorResponse{Message: new(message)}
}
