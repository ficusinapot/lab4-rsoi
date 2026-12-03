package coreifc

import (
	"context"
	"uuid"

	"lab2/payment/internal/models/entities"
)

type Payments interface {
	Create(context.Context, int) (entities.Payment, error)
	Get(context.Context, uuid.UUID) (entities.Payment, error)
	Cancel(context.Context, uuid.UUID) error
}
