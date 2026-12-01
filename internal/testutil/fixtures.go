package testutil

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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
		code, "Garage "+code,
	).Scan(&garage.ID)
	require.NoError(t, err)
	return garage
}

func InsertDriver(t *testing.T, pool *pgxpool.Pool, garage Garage, registration string) Driver {
	t.Helper()
	driver := Driver{Registration: registration, Name: "Driver " + registration}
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
	require.NoError(t, err, "insert trip %s", trip.ExternalID)
	return id
}

func AllocateTrip(t *testing.T, pool *pgxpool.Pool, externalID string, driver Driver, vehicle Vehicle) {
	t.Helper()
	tag, err := pool.Exec(t.Context(), `
		UPDATE trips
		SET driver_id = $2, vehicle_id = $3, rest_until = arrival_at + interval '8 hours', allocated_at = now()
		WHERE external_id = $1`,
		externalID, driver.ID, vehicle.ID,
	)
	require.NoError(t, err, "allocate trip %s", externalID)
	require.EqualValues(t, 1, tag.RowsAffected(), "allocate trip %s", externalID)
}

func CancelTripLocally(t *testing.T, pool *pgxpool.Pool, externalID string, at time.Time) {
	t.Helper()
	tag, err := pool.Exec(t.Context(), `
		UPDATE trips
		SET status = 'cancelled', cancelled_at = $2,
		    driver_id = NULL, vehicle_id = NULL, rest_until = NULL, allocated_at = NULL
		WHERE external_id = $1`,
		externalID, at,
	)
	require.NoError(t, err, "cancel trip %s", externalID)
	require.EqualValues(t, 1, tag.RowsAffected(), "cancel trip %s", externalID)
}

type TripRow struct {
	ExternalID      string
	GarageID        int64
	LineCode        string
	Origin          string
	Destination     string
	DepartureAt     time.Time
	ArrivalAt       time.Time
	DepartureLocal  string
	ArrivalLocal    string
	Status          string
	SourceUpdatedAt time.Time
	DriverID        *int64
	VehicleID       *int64
	RestUntil       *time.Time
	AllocatedAt     *time.Time
	CancelledAt     *time.Time
}

func LoadTrip(t *testing.T, pool *pgxpool.Pool, externalID string) TripRow {
	t.Helper()
	var row TripRow
	err := pool.QueryRow(t.Context(), `
		SELECT external_id, garage_id, line_code, origin, destination,
		       departure_at, arrival_at, departure_local::text, arrival_local::text,
		       status, source_updated_at, driver_id, vehicle_id, rest_until, allocated_at, cancelled_at
		FROM trips WHERE external_id = $1`,
		externalID,
	).Scan(
		&row.ExternalID, &row.GarageID, &row.LineCode, &row.Origin, &row.Destination,
		&row.DepartureAt, &row.ArrivalAt, &row.DepartureLocal, &row.ArrivalLocal,
		&row.Status, &row.SourceUpdatedAt, &row.DriverID, &row.VehicleID, &row.RestUntil, &row.AllocatedAt, &row.CancelledAt,
	)
	require.NoError(t, err, "load trip %s", externalID)
	row.DepartureAt = row.DepartureAt.UTC()
	row.ArrivalAt = row.ArrivalAt.UTC()
	row.SourceUpdatedAt = row.SourceUpdatedAt.UTC()
	row.RestUntil = utcOrNil(row.RestUntil)
	row.AllocatedAt = utcOrNil(row.AllocatedAt)
	row.CancelledAt = utcOrNil(row.CancelledAt)
	return row
}

func DumpTrips(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT to_jsonb(trips)::text FROM trips ORDER BY id`)
	require.NoError(t, err)
	dump, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	return dump
}

func CountTrips(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var count int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT count(*) FROM trips`).Scan(&count))
	return count
}

func utcOrNil(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}
