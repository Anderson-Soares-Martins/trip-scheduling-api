package service

import (
	"context"
	"time"

	"escala-viagens/internal/domain"
)

func (s *Service) DailySchedule(ctx context.Context, garageCode string, date time.Time) ([]domain.TripView, error) {
	garage, found, err := s.store.FindGarageByCode(ctx, garageCode)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, domain.ErrGarageNotFound(garageCode)
	}
	return s.store.ListDailySchedule(ctx, garage.ID, date)
}
