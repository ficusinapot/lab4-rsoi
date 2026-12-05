package retry

import (
	"context"
	"errors"

	"github.com/samber/oops"
	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/models/loyaltyifc"
)

const decrement = -1

type Client struct {
	upstream loyaltyifc.Client
	queue    *Queue
}

var _ loyaltyifc.Client = (*Client)(nil)

func New(upstream loyaltyifc.Client, queue *Queue) *Client {
	return &Client{upstream: upstream, queue: queue}
}

func (c *Client) ChangeLoyalty(ctx context.Context, user string, delta int) error {
	err := c.upstream.ChangeLoyalty(ctx, user, delta)
	if delta != decrement || !errors.Is(err, entities.ErrUpstreamNotSent) {
		return oops.Wrapf(err, "change loyalty")
	}
	c.queue.enqueue(user)
	return nil
}

func (c *Client) Loyalty(ctx context.Context, user string) (entities.Loyalty, error) {
	loyalty, err := c.upstream.Loyalty(ctx, user)
	return loyalty, oops.Wrapf(err, "read loyalty")
}
