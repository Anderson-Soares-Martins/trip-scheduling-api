package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func TestDailyScheduleOfTheSeedDay_D02_D14_D15(t *testing.T) {
	handler, pool := newAPI(t)
	testutil.Reseed(t, pool)
	require.Equal(t, http.StatusOK,
		post(t, handler, "/trips/V20261201001/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`).Code)

	response := get(t, handler, "/garages/GAR01/daily-schedule?date=2026-12-01")

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{
	  "garage": "GAR01",
	  "date": "2026-12-01",
	  "trips": [
	    {
	      "external_id": "V20261201003", "line_code": "L2030",
	      "origin": {"code": "BSB", "city": "Brasília"}, "destination": {"code": "GYN", "city": "Goiânia"},
	      "departure": "2026-12-01T06:00:00-03:00", "arrival": "2026-12-01T09:30:00-03:00",
	      "status": "scheduled", "allocation_status": "pending", "allocation": null
	    },
	    {
	      "external_id": "V20261201002", "line_code": "L1021",
	      "origin": {"code": "GYN", "city": "Goiânia"}, "destination": {"code": "CBA", "city": "Cuiabá"},
	      "departure": "2026-12-01T08:00:00-03:00", "arrival": "2026-12-01T21:00:00-04:00",
	      "status": "scheduled", "allocation_status": "pending", "allocation": null
	    },
	    {
	      "external_id": "V20261201005", "line_code": "L1020",
	      "origin": {"code": "CBA", "city": "Cuiabá"}, "destination": {"code": "GYN", "city": "Goiânia"},
	      "departure": "2026-12-01T10:00:00-04:00", "arrival": "2026-12-02T01:00:00-03:00",
	      "status": "cancelled", "allocation_status": "cancelled", "allocation": null
	    },
	    {
	      "external_id": "V20261201001", "line_code": "L1020",
	      "origin": {"code": "CBA", "city": "Cuiabá"}, "destination": {"code": "GYN", "city": "Goiânia"},
	      "departure": "2026-12-01T20:00:00-04:00", "arrival": "2026-12-02T11:00:00-03:00",
	      "status": "scheduled", "allocation_status": "allocated",
	      "allocation": {"driver_registration": "12345", "driver_name": "João Silva", "vehicle_prefix": "40512"}
	    },
	    {
	      "external_id": "V20261201004", "line_code": "L3040",
	      "origin": {"code": "CBA", "city": "Cuiabá"}, "destination": {"code": "PVH", "city": "Porto Velho"},
	      "departure": "2026-12-01T23:30:00-04:00", "arrival": "2026-12-02T21:30:00-04:00",
	      "status": "scheduled", "allocation_status": "pending", "allocation": null
	    }
	  ]
	}`, response.Body.String())
}

func TestDailyScheduleResponses_D30(t *testing.T) {
	cases := []struct {
		name   string
		target string
		status int
		want   string
	}{
		{
			"day without trips", "/garages/GAR01/daily-schedule?date=2026-12-05",
			http.StatusOK, `{"garage": "GAR01", "date": "2026-12-05", "trips": []}`,
		},
		{
			"missing date", "/garages/GAR01/daily-schedule",
			http.StatusBadRequest, `{"error": {"code": "invalid_date", "message": "data inválida: use o formato AAAA-MM-DD"}}`,
		},
		{
			"date that does not exist", "/garages/GAR01/daily-schedule?date=2026-02-30",
			http.StatusBadRequest, `{"error": {"code": "invalid_date", "message": "data inválida: use o formato AAAA-MM-DD"}}`,
		},
		{
			"date in another format", "/garages/GAR01/daily-schedule?date=01/12/2026",
			http.StatusBadRequest, `{"error": {"code": "invalid_date", "message": "data inválida: use o formato AAAA-MM-DD"}}`,
		},
		{
			"unknown garage", "/garages/GAR99/daily-schedule?date=2026-12-01",
			http.StatusNotFound, `{"error": {"code": "garage_not_found", "message": "garagem GAR99 não existe"}}`,
		},
		{
			"garage code is case sensitive", "/garages/gar01/daily-schedule?date=2026-12-01",
			http.StatusNotFound, `{"error": {"code": "garage_not_found", "message": "garagem gar01 não existe"}}`,
		},
		{
			"invalid date is reported before unknown garage", "/garages/GAR99/daily-schedule?date=tomorrow",
			http.StatusBadRequest, `{"error": {"code": "invalid_date", "message": "data inválida: use o formato AAAA-MM-DD"}}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handler, pool := newAPI(t)
			testutil.Reseed(t, pool)

			response := get(t, handler, c.target)

			require.Equal(t, c.status, response.Code)
			require.JSONEq(t, c.want, response.Body.String())
		})
	}
}

func TestDailyScheduleHidesUnexpectedErrors_D25(t *testing.T) {
	response := get(t, handlerWithoutDatabase(failingService{}), "/garages/GAR01/daily-schedule?date=2026-12-01")

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error": {"code": "internal_error", "message": "erro interno"}}`, response.Body.String())
}
