package migrations_test

import (
	"os"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/migrations"
)

func TestMain(m *testing.M) {
	os.Exit(testutil.Main(m))
}

func TestUpIsNoOpWhenEverythingIsApplied(t *testing.T) {
	pool := testutil.DB(t)

	applied, err := migrations.Up(t.Context(), pool)

	require.NoError(t, err)
	require.Zero(t, applied)
}

func TestEveryTerminalTimezoneLoadsInGo(t *testing.T) {
	pool := testutil.DB(t)
	testutil.Reseed(t, pool)

	rows, err := pool.Query(t.Context(), `SELECT code, timezone FROM terminals ORDER BY code`)
	require.NoError(t, err)
	defer rows.Close()

	zones := map[string]string{}
	for rows.Next() {
		var code, timezone string
		require.NoError(t, rows.Scan(&code, &timezone))
		zones[code] = timezone
	}
	require.NoError(t, rows.Err())

	require.Equal(t, map[string]string{
		"BSB": "America/Sao_Paulo",
		"CBA": "America/Cuiaba",
		"FOR": "America/Fortaleza",
		"GYN": "America/Sao_Paulo",
		"MAO": "America/Manaus",
		"PVH": "America/Porto_Velho",
	}, zones)
	for code, timezone := range zones {
		_, err := time.LoadLocation(timezone)
		require.NoError(t, err, code)
	}
}

func TestSeedStoresInstantsComputedInEachTerminalTimezone(t *testing.T) {
	pool := testutil.DB(t)
	testutil.Reseed(t, pool)

	cases := []struct {
		externalID     string
		departureLocal string
		arrivalLocal   string
		departureAt    string
		arrivalAt      string
	}{
		{"V20261201001", "2026-12-01T20:00:00", "2026-12-02T11:00:00", "2026-12-02T00:00:00Z", "2026-12-02T14:00:00Z"},
		{"V20261201002", "2026-12-01T08:00:00", "2026-12-01T21:00:00", "2026-12-01T11:00:00Z", "2026-12-02T01:00:00Z"},
		{"V20261201003", "2026-12-01T06:00:00", "2026-12-01T09:30:00", "2026-12-01T09:00:00Z", "2026-12-01T12:30:00Z"},
		{"V20261201004", "2026-12-01T23:30:00", "2026-12-02T21:30:00", "2026-12-02T03:30:00Z", "2026-12-03T01:30:00Z"},
		{"V20261201005", "2026-12-01T10:00:00", "2026-12-02T01:00:00", "2026-12-01T14:00:00Z", "2026-12-02T04:00:00Z"},
		{"V20261201101", "2026-12-01T07:00:00", "2026-12-02T09:00:00", "2026-12-01T10:00:00Z", "2026-12-02T12:00:00Z"},
		{"V20261201102", "2026-12-01T12:00:00", "2026-12-02T06:00:00", "2026-12-01T16:00:00Z", "2026-12-02T10:00:00Z"},
	}
	for _, c := range cases {
		t.Run(c.externalID, func(t *testing.T) {
			var departureLocal, arrivalLocal, departureAt, arrivalAt time.Time
			err := pool.QueryRow(t.Context(),
				`SELECT departure_local, arrival_local, departure_at, arrival_at FROM trips WHERE external_id = $1`,
				c.externalID,
			).Scan(&departureLocal, &arrivalLocal, &departureAt, &arrivalAt)
			require.NoError(t, err)

			require.Equal(t, c.departureLocal, departureLocal.Format("2006-01-02T15:04:05"))
			require.Equal(t, c.arrivalLocal, arrivalLocal.Format("2006-01-02T15:04:05"))
			require.Equal(t, c.departureAt, departureAt.UTC().Format(time.RFC3339))
			require.Equal(t, c.arrivalAt, arrivalAt.UTC().Format(time.RFC3339))
		})
	}
}

func TestSeedLeavesTripsPendingExceptTheCancelledOne(t *testing.T) {
	pool := testutil.DB(t)
	testutil.Reseed(t, pool)

	rows, err := pool.Query(t.Context(), `
		SELECT t.external_id || ' ' || g.code || ' ' || t.status
		       || CASE WHEN t.cancelled_at IS NULL THEN '' ELSE ' cancelled_at' END
		       || CASE WHEN t.driver_id IS NULL AND t.vehicle_id IS NULL AND t.rest_until IS NULL THEN '' ELSE ' allocated' END
		       || ' ' || to_char(t.source_updated_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"')
		FROM trips t JOIN garages g ON g.id = t.garage_id
		ORDER BY t.external_id`)
	require.NoError(t, err)
	defer rows.Close()

	var trips []string
	for rows.Next() {
		var line string
		require.NoError(t, rows.Scan(&line))
		trips = append(trips, line)
	}
	require.NoError(t, rows.Err())

	require.Equal(t, []string{
		"V20261201001 GAR01 scheduled 2026-11-30T14:05:00Z",
		"V20261201002 GAR01 scheduled 2026-11-30T14:05:00Z",
		"V20261201003 GAR01 scheduled 2026-11-30T14:05:00Z",
		"V20261201004 GAR01 scheduled 2026-11-30T14:05:00Z",
		"V20261201005 GAR01 cancelled cancelled_at 2026-11-30T14:05:00Z",
		"V20261201101 GAR02 scheduled 2026-11-30T14:05:00Z",
		"V20261201102 GAR02 scheduled 2026-11-30T14:05:00Z",
	}, trips)
}

func TestSeedPutsDriversAndVehiclesInTheirGarages(t *testing.T) {
	pool := testutil.DB(t)
	testutil.Reseed(t, pool)

	var drivers, vehicles string
	err := pool.QueryRow(t.Context(), `
		SELECT
		  (SELECT string_agg(g.code || ':' || d.registration, ' ' ORDER BY g.code, d.registration)
		     FROM drivers d JOIN garages g ON g.id = d.garage_id),
		  (SELECT string_agg(g.code || ':' || v.prefix, ' ' ORDER BY g.code, v.prefix)
		     FROM vehicles v JOIN garages g ON g.id = v.garage_id)`,
	).Scan(&drivers, &vehicles)
	require.NoError(t, err)

	require.Equal(t, "GAR01:12345 GAR01:23456 GAR01:34567 GAR02:45678 GAR02:56789", drivers)
	require.Equal(t, "GAR01:40512 GAR01:40513 GAR01:40514 GAR02:50101 GAR02:50102", vehicles)
}
