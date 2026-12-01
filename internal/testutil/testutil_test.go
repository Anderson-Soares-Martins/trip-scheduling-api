package testutil_test

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func TestMain(m *testing.M) {
	os.Exit(testutil.Main(m))
}

func TestInsertTripComputesInstantsFromTerminalTimezones(t *testing.T) {
	pool := testutil.DB(t)
	garage := testutil.InsertGarage(t, pool, "GAR01")

	testutil.InsertTrip(t, pool, testutil.Trip{
		ExternalID:  "V1",
		Garage:      garage,
		Origin:      "CBA",
		Destination: "GYN",
		Departure:   "2026-12-01T20:00:00",
		Arrival:     "2026-12-02T11:00:00",
	})

	var departureAt, arrivalAt time.Time
	var status string
	err := pool.QueryRow(t.Context(),
		`SELECT departure_at, arrival_at, status FROM trips WHERE external_id = 'V1'`,
	).Scan(&departureAt, &arrivalAt, &status)
	require.NoError(t, err)
	require.Equal(t, "2026-12-02T00:00:00Z", departureAt.UTC().Format(time.RFC3339))
	require.Equal(t, "2026-12-02T14:00:00Z", arrivalAt.UTC().Format(time.RFC3339))
	require.Equal(t, "scheduled", status)
}

func TestDBClearsEverythingExceptTerminals(t *testing.T) {
	pool := testutil.DB(t)
	garage := testutil.InsertGarage(t, pool, "GAR09")
	testutil.InsertDriver(t, pool, garage, "99999")
	testutil.InsertVehicle(t, pool, garage, "99999")
	testutil.InsertTrip(t, pool, testutil.Trip{
		ExternalID:  "V1",
		Garage:      garage,
		Origin:      "BSB",
		Destination: "GYN",
		Departure:   "2026-12-01T06:00:00",
		Arrival:     "2026-12-01T09:30:00",
	})

	pool = testutil.DB(t)

	var garages, drivers, vehicles, trips, terminals int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM garages), (SELECT count(*) FROM drivers),
		       (SELECT count(*) FROM vehicles), (SELECT count(*) FROM trips),
		       (SELECT count(*) FROM terminals)`,
	).Scan(&garages, &drivers, &vehicles, &trips, &terminals)
	require.NoError(t, err)
	require.Equal(t, []int{0, 0, 0, 0, 6}, []int{garages, drivers, vehicles, trips, terminals})
}
