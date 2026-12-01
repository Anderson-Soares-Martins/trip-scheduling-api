package testutil

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

var DefaultSourceUpdatedAt = time.Date(2026, 11, 30, 14, 5, 0, 0, time.UTC)

type Garage struct {
	ID   int64
	Code string
}

type Driver struct {
	ID           int64
	Registration string
	Name         string
}

type Vehicle struct {
	ID     int64
	Prefix string
}

type Trip struct {
	ExternalID      string
	Garage          Garage
	LineCode        string
	Origin          string
	Destination     string
	Departure       string
	Arrival         string
	Status          string
	SourceUpdatedAt time.Time
}

func InsertGarage(t *testing.T, pool *pgxpool.Pool, code string) Garage {
	t.Helper()
	garage := Garage{Code: code}
	err := pool.QueryRow(t.Context(),
		`INSERT INTO garages (code, name) VALUES ($1, $2) RETURNING id`,
		code, "Garagem "+code,
	).Scan(&garage.ID)
	require.NoError(t, err)
	return garage
}

func InsertDriver(t *testing.T, pool *pgxpool.Pool, garage Garage, registration string) Driver {
	t.Helper()
	driver := Driver{Registration: registration, Name: "Motorista " + registration}
	err := pool.QueryRow(t.Context(),
		`INSERT INTO drivers (registration, name, garage_id) VALUES ($1, $2, $3) RETURNING id`,
		registration, driver.Name, garage.ID,
	).Scan(&driver.ID)
	require.NoError(t, err)
	return driver
}

func InsertVehicle(t *testing.T, pool *pgxpool.Pool, garage Garage, prefix string) Vehicle {
	t.Helper()
	vehicle := Vehicle{Prefix: prefix}
	err := pool.QueryRow(t.Context(),
		`INSERT INTO vehicles (prefix, garage_id) VALUES ($1, $2) RETURNING id`,
		prefix, garage.ID,
	).Scan(&vehicle.ID)
	require.NoError(t, err)
	return vehicle
}

func InsertTrip(t *testing.T, pool *pgxpool.Pool, trip Trip) int64 {
	t.Helper()
	if trip.LineCode == "" {
		trip.LineCode = "L1000"
	}
	if trip.Status == "" {
		trip.Status = "scheduled"
	}
	if trip.SourceUpdatedAt.IsZero() {
		trip.SourceUpdatedAt = DefaultSourceUpdatedAt
	}

	var id int64
	err := pool.QueryRow(t.Context(), `
		INSERT INTO trips (
		  external_id, garage_id, line_code, origin, destination,
		  departure_at, arrival_at, departure_local, arrival_local,
		  status, source_updated_at, cancelled_at
		)
		SELECT $1, $2, $3, o.code, d.code,
		       $6::timestamp AT TIME ZONE o.timezone, $7::timestamp AT TIME ZONE d.timezone,
		       $6::timestamp, $7::timestamp,
		       $8::text, $9::timestamptz, CASE WHEN $8::text = 'cancelled' THEN $9::timestamptz END
		FROM terminals o, terminals d
		WHERE o.code = $4 AND d.code = $5
		RETURNING id`,
		trip.ExternalID, trip.Garage.ID, trip.LineCode, trip.Origin, trip.Destination,
		trip.Departure, trip.Arrival, trip.Status, trip.SourceUpdatedAt,
	).Scan(&id)
	require.NoError(t, err, "inserir viagem %s", trip.ExternalID)
	return id
}
