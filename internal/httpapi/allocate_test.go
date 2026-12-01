package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func seedAllocation(t *testing.T) (http.Handler, testutil.Garage) {
	t.Helper()
	handler, pool := newAPI(t)
	garage := testutil.InsertGarage(t, pool, "GAR01")
	testutil.InsertDriver(t, pool, garage, "12345")
	testutil.InsertDriver(t, pool, garage, "23456")
	testutil.InsertVehicle(t, pool, garage, "40512")
	testutil.InsertVehicle(t, pool, garage, "40513")
	testutil.InsertTrip(t, pool, testutil.Trip{
		ExternalID: "V20261201001", Garage: garage, LineCode: "L1020", Origin: "CBA", Destination: "GYN",
		Departure: "2026-12-01T20:00:00", Arrival: "2026-12-02T11:00:00",
	})
	testutil.InsertTrip(t, pool, testutil.Trip{
		ExternalID: "V20261201002", Garage: garage, LineCode: "L1020", Origin: "CBA", Destination: "GYN",
		Departure: "2026-12-01T21:00:00", Arrival: "2026-12-02T12:00:00",
	})
	testutil.InsertTrip(t, pool, testutil.Trip{
		ExternalID: "V20261201003", Garage: garage, Origin: "BSB", Destination: "GYN",
		Departure: "2026-12-01T08:00:00", Arrival: "2026-12-01T12:00:00", Status: "cancelled",
	})
	return handler, garage
}

func TestAllocateTripRespondsWithTheTripInScheduleFormat_D01_D15(t *testing.T) {
	handler, _ := seedAllocation(t)

	response := post(t, handler, "/trips/V20261201001/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`)

	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{
	  "external_id": "V20261201001",
	  "line_code": "L1020",
	  "origin": {"code": "CBA", "city": "Cuiabá"},
	  "destination": {"code": "GYN", "city": "Goiânia"},
	  "departure": "2026-12-01T20:00:00-04:00",
	  "arrival": "2026-12-02T11:00:00-03:00",
	  "status": "scheduled",
	  "allocation_status": "allocated",
	  "allocation": {"driver_registration": "12345", "driver_name": "Driver 12345", "vehicle_prefix": "40512"}
	}`, response.Body.String())
}

func TestAllocateTripErrorResponses_D22(t *testing.T) {
	cases := []struct {
		name   string
		target string
		body   string
		status int
		want   string
	}{
		{
			"malformed JSON", "/trips/V20261201001/allocate", `{"driver_registration": `,
			http.StatusBadRequest, `{"error": {"code": "invalid_body",
			  "message": "corpo inválido: esperado JSON no formato {\"driver_registration\": \"...\", \"vehicle_prefix\": \"...\"}"}}`,
		},
		{
			"registration and prefix in invalid formats", "/trips/V20261201001/allocate", `{"driver_registration": "12A45", "vehicle_prefix": "abc"}`,
			http.StatusUnprocessableEntity, `{"error": {"code": "invalid_body", "message": "matrícula ou prefixo em formato inválido",
			  "details": {"driver_registration": "obrigatória, com 1 a 8 dígitos", "vehicle_prefix": "obrigatório, com 1 a 6 caracteres entre A-Z e 0-9"}}}`,
		},
		{
			"unknown trip in the URL", "/trips/V999/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`,
			http.StatusNotFound, `{"error": {"code": "trip_not_found", "message": "viagem V999 não existe"}}`,
		},
		{
			"unknown driver in the body", "/trips/V20261201001/allocate", `{"driver_registration": "99999", "vehicle_prefix": "40512"}`,
			http.StatusUnprocessableEntity, `{"error": {"code": "driver_not_found", "message": "motorista 99999 não existe"}}`,
		},
		{
			"cancelled trip", "/trips/V20261201003/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`,
			http.StatusConflict, `{"error": {"code": "trip_cancelled", "message": "viagem V20261201003 está cancelada"}}`,
		},
		{
			"driver already on an overlapping trip", "/trips/V20261201002/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40513"}`,
			http.StatusConflict, `{"error": {"code": "driver_conflict", "message": "motorista 12345 já está em outra viagem nesse horário",
			  "details": {"conflicting_trip": "V20261201001"}}}`,
		},
		{
			"vehicle already on an overlapping trip", "/trips/V20261201002/allocate", `{"driver_registration": "23456", "vehicle_prefix": "40512"}`,
			http.StatusConflict, `{"error": {"code": "vehicle_conflict", "message": "veículo 40512 já está em outra viagem nesse horário"}}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handler, _ := seedAllocation(t)
			require.Equal(t, http.StatusOK,
				post(t, handler, "/trips/V20261201001/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`).Code)

			response := post(t, handler, c.target, c.body)

			require.Equal(t, c.status, response.Code)
			require.JSONEq(t, c.want, response.Body.String())
		})
	}
}

func TestAllocateTripHidesUnexpectedErrors_D25(t *testing.T) {
	response := post(t, handlerWithoutDatabase(failingService{}), "/trips/V20261201001/allocate",
		`{"driver_registration": "12345", "vehicle_prefix": "40512"}`)

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error": {"code": "internal_error", "message": "erro interno"}}`, response.Body.String())
}
