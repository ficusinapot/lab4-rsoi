package coreifc

import (
	"context"
	"uuid"

	"lab2/gateway/internal/models/entities"
)

type Bookings interface {
	Hotels(context.Context, entities.PageQuery) (entities.Page, error)
	List(context.Context, string) ([]entities.Reservation, error)
	Get(context.Context, uuid.UUID, string) (entities.Reservation, error)
	Me(context.Context, string) (entities.UserInfo, error)
	Loyalty(context.Context, string) (entities.Loyalty, error)
	Create(context.Context, string, entities.CreateRequest) (entities.Created, error)
	Cancel(context.Context, uuid.UUID, string) error
}
