package repos

import (
	"context"
	"database/sql"
	"errors"
	"math"

	"lab2/loyalty/ent"
	"lab2/loyalty/ent/loyalty"
	"lab2/loyalty/internal/models/entities"
	"lab2/loyalty/internal/postgres/converters"
	"lab2/platform/observability/metrics"

	"github.com/samber/oops"
)

type Repository struct{ client *ent.Client }

func New(client *ent.Client) *Repository { return &Repository{client: client} }

func (r *Repository) ensure(ctx context.Context, name string) error {
	return oops.Wrapf(r.client.Loyalty.Create().
		SetUsername(name).
		SetDiscount(5).
		OnConflictColumns(loyalty.FieldUsername).
		Ignore().
		Exec(ctx), "initialize loyalty")
}

func (r *Repository) Get(ctx context.Context, name string) (_ entities.Loyalty, err error) {
	defer metrics.Instrument(metrics.PreInstrument(ctx, r.Get), &err)
	if err = r.ensure(ctx, name); err != nil {
		return entities.Loyalty{}, err
	}
	row, err := r.client.Loyalty.Query().
		Where(loyalty.UsernameEQ(name)).
		Only(ctx)
	if err != nil {
		return entities.Loyalty{}, oops.Wrapf(err, "get loyalty")
	}
	return converters.Loyalty(row), nil
}

func (r *Repository) Change(ctx context.Context, name string, delta int) (_ entities.Loyalty, err error) {
	defer metrics.Instrument(metrics.PreInstrument(ctx, r.Change), &err)
	if err = r.ensure(ctx, name); err != nil {
		return entities.Loyalty{}, err
	}
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return entities.Loyalty{}, oops.Wrapf(err, "begin loyalty change")
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, oops.Wrapf(rollbackErr, "rollback loyalty change"))
		}
	}()
	row, err := tx.Loyalty.Query().
		Where(loyalty.UsernameEQ(name)).
		ForUpdate().
		Only(ctx)
	if err != nil {
		return entities.Loyalty{}, oops.Wrapf(err, "lock loyalty")
	}
	if row.ReservationCount == math.MaxInt32 && delta > 0 {
		return entities.Loyalty{}, oops.Wrap(entities.ErrInvalidInput)
	}
	count := max(0, row.ReservationCount+delta)
	item := entities.ForCount(count)
	err = tx.Loyalty.UpdateOneID(row.ID).
		SetReservationCount(count).
		SetStatus(loyalty.Status(item.Status)).
		SetDiscount(item.Discount).
		Exec(ctx)
	if err != nil {
		return entities.Loyalty{}, oops.Wrapf(err, "update loyalty")
	}
	if err = tx.Commit(); err != nil {
		return entities.Loyalty{}, oops.Wrapf(err, "commit loyalty change")
	}
	return item, nil
}
