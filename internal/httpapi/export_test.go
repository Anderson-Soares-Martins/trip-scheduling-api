package httpapi_test

import (
	"flag"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files in testdata")

func TestExportOfTheSeedDayMatchesTheGoldenFile_D16(t *testing.T) {
	handler, pool := newAPI(t)
	testutil.Reseed(t, pool)
	require.Equal(t, http.StatusOK,
		post(t, handler, "/trips/V20261201001/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`).Code)
	golden := filepath.Join("testdata", "schedule_GAR01_20261201.txt")

	response := get(t, handler, "/garages/GAR01/export?date=2026-12-01")

	require.Equal(t, http.StatusOK, response.Code, response.Body.String())
	require.Equal(t, "text/plain; charset=us-ascii", response.Header().Get("Content-Type"))
	require.Equal(t, `attachment; filename="schedule_GAR01_20261201.txt"`, response.Header().Get("Content-Disposition"))
	if *updateGolden {
		require.NoError(t, os.WriteFile(golden, response.Body.Bytes(), 0o644))
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err)
	require.Equal(t, string(want), response.Body.String())
}

func TestExportOfADayWithoutTripsHasOnlyHeaderAndFooter_D16(t *testing.T) {
	handler, pool := newAPI(t)
	testutil.Reseed(t, pool)

	response := get(t, handler, "/garages/GAR02/export?date=2026-12-05")

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, `attachment; filename="schedule_GAR02_20261205.txt"`, response.Header().Get("Content-Disposition"))
	require.Equal(t,
		"1GAR02 2026120520261201150000"+strings.Repeat(" ", 51)+"\n"+
			"9000000000000000000"+strings.Repeat(" ", 61)+"\n",
		response.Body.String())
}

func TestExportValidatesLikeTheDailySchedule_D30(t *testing.T) {
	cases := []struct {
		name   string
		target string
		status int
		want   string
	}{
		{
			"invalid date", "/garages/GAR01/export?date=2026-12-32",
			http.StatusBadRequest, `{"error": {"code": "invalid_date", "message": "data inválida: use o formato AAAA-MM-DD"}}`,
		},
		{
			"unknown garage", "/garages/GAR99/export?date=2026-12-01",
			http.StatusNotFound, `{"error": {"code": "garage_not_found", "message": "garagem GAR99 não existe"}}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handler, pool := newAPI(t)
			testutil.Reseed(t, pool)

			response := get(t, handler, c.target)

			require.Equal(t, c.status, response.Code)
			require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
			require.Empty(t, response.Header().Get("Content-Disposition"))
			require.JSONEq(t, c.want, response.Body.String())
		})
	}
}

func TestExportHidesUnexpectedErrors_D25_D31(t *testing.T) {
	response := get(t, handlerWithoutDatabase(failingService{}), "/garages/GAR01/export?date=2026-12-01")

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error": {"code": "internal_error", "message": "erro interno"}}`, response.Body.String())
}
