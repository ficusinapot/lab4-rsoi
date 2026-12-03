package repos

import (
	"context"
	"net/http"

	"github.com/samber/oops"
	"lab2/gateway/internal/clients/contracts"
	"lab2/gateway/internal/httpclient"
	"lab2/gateway/internal/loyalty/converters"
	"lab2/gateway/internal/models/entities"
)

type Repository struct {
	client *contracts.ClientWithResponses
}

func New(transport *httpclient.Client, baseURL string) (*Repository, error) {
	client, err := contracts.NewClientWithResponses(baseURL, contracts.WithHTTPClient(transport))
	if err != nil {
		return nil, oops.Wrapf(err, "create loyalty API client")
	}
	return &Repository{client: client}, nil
}

func (r *Repository) Loyalty(ctx context.Context, user string) (entities.Loyalty, error) {
	response, err := r.client.GetLoyaltyWithResponse(ctx, &contracts.GetLoyaltyParams{XUserName: user})
	if err != nil {
		return entities.Loyalty{}, oops.Wrapf(httpclient.ResponseReadError(err), "get loyalty")
	}
	if err := httpclient.CheckStatus(response.HTTPResponse, http.StatusOK); err != nil {
		return entities.Loyalty{}, oops.Wrapf(err, "get loyalty")
	}
	if response.JSON200 == nil {
		return entities.Loyalty{}, entities.ErrUpstreamUnavailable
	}
	return converters.Entity(*response.JSON200), nil
}

func (r *Repository) ChangeLoyalty(ctx context.Context, user string, delta int) error {
	params := &contracts.IncreaseLoyaltyParams{XUserName: user}
	if delta < 0 {
		response, err := r.client.DecreaseLoyaltyWithResponse(ctx, &contracts.DecreaseLoyaltyParams{XUserName: user})
		if err != nil {
			return oops.Wrapf(httpclient.ResponseReadError(err), "decrease loyalty")
		}
		return oops.Wrap(httpclient.CheckStatus(response.HTTPResponse, http.StatusOK))
	}
	response, err := r.client.IncreaseLoyaltyWithResponse(ctx, params)
	if err != nil {
		return oops.Wrapf(httpclient.ResponseReadError(err), "increase loyalty")
	}
	return oops.Wrap(httpclient.CheckStatus(response.HTTPResponse, http.StatusOK))
}
