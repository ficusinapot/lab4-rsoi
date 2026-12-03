package loyalties

import (
	"context"
	"strings"
	"unicode/utf8"

	"lab2/loyalty/internal/models/dbifc"
	"lab2/loyalty/internal/models/entities"

	"github.com/samber/oops"
)

type Service struct {
	repo dbifc.Loyalties
}

func New(repo dbifc.Loyalties) *Service {
	return &Service{repo: repo}
}

func validate(name string) error {
	if strings.TrimSpace(name) == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 80 {
		return oops.Wrap(entities.ErrInvalidInput)
	}
	return nil
}

func (s *Service) Get(ctx context.Context, name string) (entities.Loyalty, error) {
	if err := validate(name); err != nil {
		return entities.Loyalty{}, err
	}
	item, err := s.repo.Get(ctx, name)
	return item, oops.Wrapf(err, "get loyalty")
}

func (s *Service) Change(ctx context.Context, name string, delta int) (entities.Loyalty, error) {
	if err := validate(name); err != nil {
		return entities.Loyalty{}, err
	}
	if delta != 1 && delta != -1 {
		return entities.Loyalty{}, oops.Wrap(entities.ErrInvalidInput)
	}
	item, err := s.repo.Change(ctx, name, delta)
	return item, oops.Wrapf(err, "change loyalty")
}
