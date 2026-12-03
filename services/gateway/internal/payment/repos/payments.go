package repos

import (
	"context"
	"net/http"
	"uuid"

	"github.com/samber/oops"
	"lab2/gateway/internal/clients/contracts"
	"lab2/gateway/internal/httpclient"
	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/payment/converters"
)

type Repository struct {
	client *contracts.ClientWithResponses
}

func New(transport *httpclient.Client, baseURL string) (*Repository, error) {
	client, err := contracts.NewClientWithResponses(baseURL, contracts.WithHTTPClient(transport))
	if err != nil {
		return nil, oops.Wrapf(err, "create payment API client")
	}
	return &Repository{client: client}, nil
}

func (r *Repository) Payment(ctx context.Context, id uuid.UUID) (entities.Payment, error) {
	response, err := r.client.GetPaymentWithResponse(ctx, id)
	if err != nil {
		return entities.Payment{}, oops.Wrapf(httpclient.ResponseReadError(err), "get payment")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusOK); err != nil {
		return entities.Payment{}, oops.Wrapf(err, "get payment")
	}
	if response.JSON200 == nil {
		return entities.Payment{}, entities.ErrUpstreamUnavailable
	}
	return converters.Entity(*response.JSON200), nil
}

func (r *Repository) CreatePayment(ctx context.Context, price int) (entities.InternalPayment, error) {
	response, err := r.client.CreatePaymentWithResponse(ctx, converters.NewCreateRequest(price))
	if err != nil {
		return entities.InternalPayment{}, oops.Wrapf(httpclient.ResponseReadError(err), "create payment")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusCreated); err != nil {
		return entities.InternalPayment{}, oops.Wrapf(err, "create payment")
	}
	if response.JSON201 == nil {
		return entities.InternalPayment{}, entities.ErrUpstreamUnavailable
	}
	return converters.InternalEntity(*response.JSON201), nil
}

func (r *Repository) CancelPayment(ctx context.Context, id uuid.UUID) error {
	response, err := r.client.CancelPaymentWithResponse(ctx, id)
	if err != nil {
		return oops.Wrapf(httpclient.ResponseReadError(err), "cancel payment")
	}
	return oops.Wrap(httpclient.CheckStatus(response.HTTPResponse, http.StatusNoContent))
}
