package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

func (s *Store) FindGarageByCode(ctx context.Context, code string) (domain.Garage, bool, error) {
	garage := domain.Garage{Code: code}
	err := s.pool.QueryRow(ctx, `SELECT id FROM garages WHERE code = $1`, code).Scan(&garage.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Garage{}, false, nil
	}
	if err != nil {
		return domain.Garage{}, false, fmt.Errorf("find garage %s: %w", code, err)
	}
	return garage, true, nil
}

func (s *Store) ListDailySchedule(ctx context.Context, garageID int64, date time.Time) ([]domain.TripView, error) {
	day := date.Format(time.DateOnly)
	rows, err := s.pool.Query(ctx, tripViewSelect+`
		WHERE t.garage_id = $1
		  AND t.departure_local >= $2::date
		  AND t.departure_local < $2::date + 1
		ORDER BY t.departure_at, t.external_id`,
		garageID, day,
	)
	if err != nil {
		return nil, fmt.Errorf("list schedule of garage %d on %s: %w", garageID, day, err)
	}
	defer rows.Close()

	cache := locations{}
	views := []domain.TripView{}
	for rows.Next() {
		view, err := scanTripView(rows, cache)
		if err != nil {
			return nil, fmt.Errorf("scan schedule trip: %w", err)
		}
		views = append(views, view)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schedule of garage %d on %s: %w", garageID, day, err)
	}
	return views, nil
}
