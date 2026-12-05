package bookings

import (
	"errors"

	"github.com/samber/oops"
	"lab2/gateway/internal/models/entities"
)

func loyaltyReadError(err error) error {
	if errors.Is(err, entities.ErrUpstreamUnavailable) || errors.Is(err, entities.ErrUpstreamTimeout) {
		err = errors.Join(entities.ErrLoyaltyUnavailable, err)
	}
	return oops.Wrapf(err, "get loyalty")
}
