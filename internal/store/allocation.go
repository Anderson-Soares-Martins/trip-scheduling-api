package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

const (
	exclusionViolation = "23P01"
	deadlockDetected   = "40P01"
)

var (
	ErrDriverOverlap  = errors.New("driver allocation overlaps another trip of the same driver")
	ErrVehicleOverlap = errors.New("vehicle allocation overlaps another trip of the same vehicle")
)

var overlapByConstraint = map[string]error{
	"trips_driver_no_overlap":  ErrDriverOverlap,
	"trips_vehicle_no_overlap": ErrVehicleOverlap,
}

type Allocation struct {
	TripID      int64
	DriverID    int64
	VehicleID   int64
	Departure   time.Time
	Arrival     time.Time
	RestUntil   time.Time
	AllocatedAt time.Time
}

type DriverConflict struct {
	ExternalID string
	Overlaps   bool
}

func IsDeadlock(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == deadlockDetected
}

func (t Tx) LockDriverByRegistration(ctx context.Context, registration string) (domain.Driver, bool, error) {
	driver := domain.Driver{Registration: registration}
	err := t.tx.QueryRow(ctx,
		`SELECT id, name, garage_id FROM drivers WHERE registration = $1 FOR NO KEY UPDATE`,
		registration,
	).Scan(&driver.ID, &driver.Name, &driver.GarageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Driver{}, false, nil
	}
	if err != nil {
		return domain.Driver{}, false, fmt.Errorf("lock driver %s: %w", registration, err)
	}
	return driver, true, nil
}

func (t Tx) LockVehicleByPrefix(ctx context.Context, prefix string) (domain.Vehicle, bool, error) {
	vehicle := domain.Vehicle{Prefix: prefix}
	err := t.tx.QueryRow(ctx,
		`SELECT id, garage_id FROM vehicles WHERE prefix = $1 FOR NO KEY UPDATE`,
		prefix,
	).Scan(&vehicle.ID, &vehicle.GarageID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Vehicle{}, false, nil
	}
	if err != nil {
		return domain.Vehicle{}, false, fmt.Errorf("lock vehicle %s: %w", prefix, err)
	}
	return vehicle, true, nil
}

func (t Tx) AllocateTrip(ctx context.Context, allocation Allocation) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE trips SET
		  driver_id = $2, vehicle_id = $3, rest_until = $4, allocated_at = $5, updated_at = now()
		WHERE id = $1
		  AND (driver_id, vehicle_id, rest_until) IS DISTINCT FROM ($2, $3, $4)`,
		allocation.TripID, allocation.DriverID, allocation.VehicleID, allocation.RestUntil, allocation.AllocatedAt,
	)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == exclusionViolation {
		if overlap, known := overlapByConstraint[pgErr.ConstraintName]; known {
			return overlap
		}
	}
	if err != nil {
		return fmt.Errorf("allocate trip %d: %w", allocation.TripID, err)
	}
	return nil
}

func (s *Store) FindDriverConflict(ctx context.Context, allocation Allocation) (DriverConflict, bool, error) {
	var conflict DriverConflict
	err := s.pool.QueryRow(ctx, `
		SELECT external_id,
		       tstzrange(departure_at, arrival_at, '[)') && tstzrange($3, $4, '[)') AS overlapping
		FROM trips
		WHERE driver_id = $1
		  AND id <> $2
		  AND tstzrange(departure_at, rest_until, '[)') && tstzrange($3, $5, '[)')
		ORDER BY overlapping DESC, departure_at, external_id
		LIMIT 1`,
		allocation.DriverID, allocation.TripID, allocation.Departure, allocation.Arrival, allocation.RestUntil,
	).Scan(&conflict.ExternalID, &conflict.Overlaps)
	if errors.Is(err, pgx.ErrNoRows) {
		return DriverConflict{}, false, nil
	}
	if err != nil {
		return DriverConflict{}, false, fmt.Errorf("find conflicting trip of driver %d: %w", allocation.DriverID, err)
	}
	return conflict, true, nil
}
