package entities

import "errors"

var (
	ErrInvalidInput        = errors.New("invalid input")
	ErrNotFound            = errors.New("not found")
	ErrUpstreamUnavailable = errors.New("upstream unavailable")
	ErrUpstreamTimeout     = errors.New("upstream timeout")
)

// ErrUpstreamNotSent means the transport could not send the request.
var ErrUpstreamNotSent = errors.New("upstream request not sent")

// ErrLoyaltyUnavailable identifies a temporary failure of the loyalty service.
var ErrLoyaltyUnavailable = errors.New("Loyalty Service unavailable")
