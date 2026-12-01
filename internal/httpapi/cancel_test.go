package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

const cancelledTripBody = `{
  "external_id": "V20261201001",
  "line_code": "L1020",
  "origin": {"code": "CBA", "city": "Cuiabá"},
  "destination": {"code": "GYN", "city": "Goiânia"},
  "departure": "2026-12-01T20:00:00-04:00",
  "arrival": "2026-12-02T11:00:00-03:00",
  "status": "cancelled",
  "allocation_status": "cancelled",
  "allocation": null
}`

func TestCancelTripReleasesTheAllocationAndAnswersTheSameTwice_D13(t *testing.T) {
	handler, _ := seedAllocation(t)
	require.Equal(t, http.StatusOK,
		post(t, handler, "/trips/V20261201001/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`).Code)

	first := post(t, handler, "/trips/V20261201001/cancel", "")
	second := post(t, handler, "/trips/V20261201001/cancel", "")

	require.Equal(t, http.StatusOK, first.Code)
	require.JSONEq(t, cancelledTripBody, first.Body.String())
	require.Equal(t, http.StatusOK, second.Code)
	require.JSONEq(t, cancelledTripBody, second.Body.String())
	reallocation := post(t, handler, "/trips/V20261201002/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`)
	require.Equal(t, http.StatusOK, reallocation.Code, reallocation.Body.String())
}

func TestCancelUnknownTripIsNotFound(t *testing.T) {
	handler, _ := seedAllocation(t)

	response := post(t, handler, "/trips/V999/cancel", "")

	require.Equal(t, http.StatusNotFound, response.Code)
	require.JSONEq(t, `{"error": {"code": "trip_not_found", "message": "viagem V999 não existe"}}`, response.Body.String())
}

func TestAllocateAfterCancelIsConflict(t *testing.T) {
	handler, _ := seedAllocation(t)
	require.Equal(t, http.StatusOK, post(t, handler, "/trips/V20261201001/cancel", "").Code)

	response := post(t, handler, "/trips/V20261201001/allocate", `{"driver_registration": "12345", "vehicle_prefix": "40512"}`)

	require.Equal(t, http.StatusConflict, response.Code)
	require.JSONEq(t, `{"error": {"code": "trip_cancelled", "message": "viagem V20261201001 está cancelada"}}`, response.Body.String())
}

func TestCancelTripHidesUnexpectedErrors_D25(t *testing.T) {
	response := post(t, handlerWithoutDatabase(failingService{}), "/trips/V20261201001/cancel", "")

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error": {"code": "internal_error", "message": "erro interno"}}`, response.Body.String())
}
