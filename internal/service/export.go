package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/export"
)

func (s *Service) ExportSchedule(ctx context.Context, garageCode string, date time.Time) ([]byte, error) {
	trips, err := s.DailySchedule(ctx, garageCode, date)
	if err != nil {
		return nil, err
	}
	file, err := export.Build(export.Header{GarageCode: garageCode, Date: date, GeneratedAt: s.clock.Now()}, trips)
	if err != nil {
		return nil, fmt.Errorf("export schedule of %s on %s: %w", garageCode, date.Format(time.DateOnly), err)
	}
	return file, nil
}
