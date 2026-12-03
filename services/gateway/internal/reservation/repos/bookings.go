package repos

import (
	"context"
	"net/http"
	"uuid"

	"lab2/gateway/internal/clients/contracts"
	"lab2/gateway/internal/httpclient"
	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/reservation/converters"

	"github.com/samber/oops"
)

type Repository struct {
	client *contracts.ClientWithResponses
}

func New(transport *httpclient.Client, baseURL string) (*Repository, error) {
	client, err := contracts.NewClientWithResponses(baseURL, contracts.WithHTTPClient(transport))
	if err != nil {
		return nil, oops.Wrapf(err, "create reservation API client")
	}
	return &Repository{client: client}, nil
}

func (r *Repository) Hotels(ctx context.Context, query entities.PageQuery) (entities.Page, error) {
	response, err := r.client.ListHotelsWithResponse(ctx, &contracts.ListHotelsParams{Page: query.Page, Size: query.Size})
	if err != nil {
		return entities.Page{}, upstreamError(err, "list hotels")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusOK); err != nil {
		return entities.Page{}, oops.Wrapf(err, "list hotels")
	}
	if response.JSON200 == nil {
		return entities.Page{}, entities.ErrUpstreamUnavailable
	}
	return converters.PageEntity(*response.JSON200), nil
}

func (r *Repository) Hotel(ctx context.Context, id uuid.UUID) (entities.Hotel, error) {
	response, err := r.client.GetHotelWithResponse(ctx, id)
	if err != nil {
		return entities.Hotel{}, upstreamError(err, "get hotel")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusOK); err != nil {
		return entities.Hotel{}, oops.Wrapf(err, "get hotel")
	}
	if response.JSON200 == nil {
		return entities.Hotel{}, entities.ErrUpstreamUnavailable
	}
	return converters.HotelEntity(*response.JSON200), nil
}

func (r *Repository) Reservations(ctx context.Context, user string) ([]entities.InternalReservation, error) {
	response, err := r.client.ListReservationsWithResponse(ctx, &contracts.ListReservationsParams{XUserName: user})
	if err != nil {
		return nil, upstreamError(err, "list reservations")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusOK); err != nil {
		return nil, oops.Wrapf(err, "list reservations")
	}
	if response.JSON200 == nil {
		return nil, entities.ErrUpstreamUnavailable
	}
	items := make([]entities.InternalReservation, len(*response.JSON200))
	for i, item := range *response.JSON200 {
		items[i] = converters.ReservationEntity(item)
	}
	return items, nil
}

func (r *Repository) Reservation(ctx context.Context, id uuid.UUID, user string) (entities.InternalReservation, error) {
	response, err := r.client.GetReservationWithResponse(ctx, id, &contracts.GetReservationParams{XUserName: user})
	if err != nil {
		return entities.InternalReservation{}, upstreamError(err, "get reservation")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusOK); err != nil {
		return entities.InternalReservation{}, oops.Wrapf(err, "get reservation")
	}
	if response.JSON200 == nil {
		return entities.InternalReservation{}, entities.ErrUpstreamUnavailable
	}
	return converters.ReservationEntity(*response.JSON200), nil
}

func (r *Repository) CreateReservation(
	ctx context.Context, user string, input entities.InternalCreate,
) (entities.InternalReservation, error) {
	response, err := r.client.CreateReservationWithResponse(ctx,
		&contracts.CreateReservationParams{XUserName: user}, converters.NewCreateRequest(input))
	if err != nil {
		return entities.InternalReservation{}, upstreamError(err, "create reservation")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusCreated); err != nil {
		return entities.InternalReservation{}, oops.Wrapf(err, "create reservation")
	}
	if response.JSON201 == nil {
		return entities.InternalReservation{}, entities.ErrUpstreamUnavailable
	}
	return converters.ReservationEntity(*response.JSON201), nil
}

func (r *Repository) CancelReservation(ctx context.Context, id uuid.UUID, user string) error {
	response, err := r.client.CancelReservationWithResponse(ctx, id, &contracts.CancelReservationParams{XUserName: user})
	if err != nil {
		return upstreamError(err, "cancel reservation")
	}
	return oops.Wrap(httpclient.CheckStatus(response.HTTPResponse, http.StatusNoContent))
}

func upstreamError(err error, operation string) error {
	return oops.With("operation", operation).Wrap(httpclient.ResponseReadError(err))
}
