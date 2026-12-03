package paymentifc

import (
	"context"
	"uuid"

	"lab2/gateway/internal/models/entities"
)

type Payments interface {
	Payment(context.Context, uuid.UUID) (entities.Payment, error)
	CreatePayment(context.Context, int) (entities.InternalPayment, error)
	CancelPayment(context.Context, uuid.UUID) error
}
