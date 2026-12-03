package bookings

import (
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/samber/oops"
	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/models/loyaltyifc"
	"lab2/gateway/internal/models/paymentifc"
	"lab2/gateway/internal/models/reservationifc"
)

type Service struct {
	reservations   reservationifc.Bookings
	payments       paymentifc.Payments
	loyalty        loyaltyifc.Client
	concurrency    int
	pendingMu      sync.Mutex
	pendingLoyalty map[string]int
}

func New(
	reservations reservationifc.Bookings,
	payments paymentifc.Payments,
	loyalty loyaltyifc.Client,
	concurrency int,
) *Service {
	return &Service{
		reservations:   reservations,
		payments:       payments,
		loyalty:        loyalty,
		concurrency:    concurrency,
		pendingLoyalty: make(map[string]int),
	}
}

func validateUser(name string) error {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
		return oops.Wrap(entities.ErrInvalidInput)
	}
	return nil
}
