package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

type StoredTrip struct {
	ID          int64
	Trip        domain.Trip
	Allocated   bool
	CancelledAt *time.Time
}

func (t Tx) FindTripForUpdate(ctx context.Context, externalID string) (StoredTrip, bool, error) {
	var (
		stored StoredTrip
		status string
	)
	err := t.tx.QueryRow(ctx, `
		SELECT id, external_id, garage_id, line_code, origin, destination,
		       departure_at, arrival_at, status, source_updated_at,
		       driver_id IS NOT NULL, cancelled_at
		FROM trips
		WHERE external_id = $1
		FOR UPDATE`,
		externalID,
	).Scan(
		&stored.ID, &stored.Trip.ExternalID, &stored.Trip.GarageID, &stored.Trip.LineCode,
		&stored.Trip.Origin, &stored.Trip.Destination, &stored.Trip.Departure, &stored.Trip.Arrival,
		&status, &stored.Trip.SourceUpdatedAt, &stored.Allocated, &stored.CancelledAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return StoredTrip{}, false, nil
	}
	if err != nil {
		return StoredTrip{}, false, fmt.Errorf("find trip %s for update: %w", externalID, err)
	}
	stored.Trip.Status = domain.Status(status)
	return stored, true, nil
}

func (t Tx) InsertTripIfAbsent(ctx context.Context, trip domain.Trip, cancelledAt *time.Time) (bool, error) {
	var id int64
	err := t.tx.QueryRow(ctx, `
		INSERT INTO trips (
		  external_id, garage_id, line_code, origin, destination,
		  departure_at, arrival_at, departure_local, arrival_local,
		  status, source_updated_at, cancelled_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		ON CONFLICT (external_id) DO NOTHING
		RETURNING id`,
		trip.ExternalID, trip.GarageID, trip.LineCode, trip.Origin, trip.Destination,
		trip.Departure, trip.Arrival, trip.Departure, trip.Arrival,
		string(trip.Status), trip.SourceUpdatedAt, cancelledAt,
	).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("insert trip %s: %w", trip.ExternalID, err)
	}
	return true, nil
}

func (t Tx) UpdateTrip(ctx context.Context, id int64, trip domain.Trip, cancelledAt *time.Time, removeAllocation bool) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE trips SET
		  garage_id = $2, line_code = $3, origin = $4, destination = $5,
		  departure_at = $6, arrival_at = $7, departure_local = $8, arrival_local = $9,
		  status = $10, source_updated_at = $11, cancelled_at = $12,
		  driver_id    = CASE WHEN $13::boolean THEN NULL ELSE driver_id END,
		  vehicle_id   = CASE WHEN $13::boolean THEN NULL ELSE vehicle_id END,
		  rest_until   = CASE WHEN $13::boolean THEN NULL ELSE rest_until END,
		  allocated_at = CASE WHEN $13::boolean THEN NULL ELSE allocated_at END,
		  updated_at = now()
		WHERE id = $1`,
		id, trip.GarageID, trip.LineCode, trip.Origin, trip.Destination,
		trip.Departure, trip.Arrival, trip.Departure, trip.Arrival,
		string(trip.Status), trip.SourceUpdatedAt, cancelledAt, removeAllocation,
	)
	if err != nil {
		return fmt.Errorf("update trip %s: %w", trip.ExternalID, err)
	}
	return nil
}
