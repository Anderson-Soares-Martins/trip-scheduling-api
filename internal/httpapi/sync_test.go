package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

const syncBatch = `{"trips": [
  {"external_id": "V20261201001", "garage_code": "GAR01", "line_code": "L1020", "origin": "CBA", "destination": "GYN",
   "departure": "2026-12-01T20:00:00", "arrival": "2026-12-02T11:00:00", "status": "scheduled", "updated_at": "2026-11-30T14:05:00Z"},
  {"external_id": "V20261201002", "garage_code": "GAR01", "line_code": "L1020", "origin": "GYN", "destination": "CBA",
   "departure": "2026-12-01T08:00:00", "arrival": "2026-12-01T21:00:00", "status": "scheduled", "updated_at": "2026-11-30T14:05:00Z"},
  {"external_id": "V20261201009", "garage_code": "GAR01", "line_code": "L1020", "origin": "XYZ", "destination": "GYN",
   "departure": "2026-12-01T20:00:00", "arrival": "2026-12-02T11:00:00", "status": "scheduled", "updated_at": "2026-11-30T14:05:00Z"}
]}`

func TestSyncTripsRespondsWithSummaryAndResultPerItem(t *testing.T) {
	handler, pool := newAPI(t)
	testutil.InsertGarage(t, pool, "GAR01")

	first := post(t, handler, "/sync/trips", syncBatch)
	second := post(t, handler, "/sync/trips", syncBatch)

	require.Equal(t, http.StatusOK, first.Code)
	require.Equal(t, "application/json; charset=utf-8", first.Header().Get("Content-Type"))
	require.JSONEq(t, `{
	  "summary": {"received": 3, "created": 2, "updated": 0, "ignored": 0, "failed": 1},
	  "results": [
	    {"index": 0, "external_id": "V20261201001", "outcome": "created"},
	    {"index": 1, "external_id": "V20261201002", "outcome": "created"},
	    {"index": 2, "external_id": "V20261201009", "outcome": "failed",
	     "errors": [{"field": "origin", "message": "terminal XYZ não existe"}]}
	  ]
	}`, first.Body.String())
	require.Equal(t, http.StatusOK, second.Code)
	require.JSONEq(t, `{
	  "summary": {"received": 3, "created": 0, "updated": 0, "ignored": 2, "failed": 1},
	  "results": [
	    {"index": 0, "external_id": "V20261201001", "outcome": "ignored", "reason": "same_version"},
	    {"index": 1, "external_id": "V20261201002", "outcome": "ignored", "reason": "same_version"},
	    {"index": 2, "external_id": "V20261201009", "outcome": "failed",
	     "errors": [{"field": "origin", "message": "terminal XYZ não existe"}]}
	  ]
	}`, second.Body.String())
}

func TestSyncTripsReportsAllocationRemoved_D11(t *testing.T) {
	handler, pool := newAPI(t)
	garage := testutil.InsertGarage(t, pool, "GAR01")
	post(t, handler, "/sync/trips", syncBatch)
	testutil.AllocateTrip(t, pool, "V20261201001",
		testutil.InsertDriver(t, pool, garage, "12345"), testutil.InsertVehicle(t, pool, garage, "40512"))

	response := post(t, handler, "/sync/trips", `{"trips": [
	  {"external_id": "V20261201001", "garage_code": "GAR01", "line_code": "L1020", "origin": "CBA", "destination": "GYN",
	   "departure": "2026-12-01T21:00:00", "arrival": "2026-12-02T12:00:00", "status": "scheduled", "updated_at": "2026-11-30T15:00:00Z"}
	]}`)

	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{
	  "summary": {"received": 1, "created": 0, "updated": 1, "ignored": 0, "failed": 0},
	  "results": [{"index": 0, "external_id": "V20261201001", "outcome": "updated", "allocation_removed": true}]
	}`, response.Body.String())
}

func TestSyncTripsAcceptsEmptyBatch_D26(t *testing.T) {
	handler, _ := newAPI(t)

	response := post(t, handler, "/sync/trips", `{"trips": []}`)

	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, `{
	  "summary": {"received": 0, "created": 0, "updated": 0, "ignored": 0, "failed": 0},
	  "results": []
	}`, response.Body.String())
}

func TestSyncTripsRejectsInvalidBody_D26(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"malformed JSON", `{"trips": [`},
		{"empty body", ``},
		{"trips missing", `{}`},
		{"trips null", `{"trips": null}`},
		{"body is not an object", `[]`},
		{"wrong type inside an item", `{"trips": [{"external_id": 1}]}`},
		{"trailing data", `{"trips": []} {"trips": []}`},
		{"body larger than 2 MiB", `{"trips": [], "padding": "` + strings.Repeat("x", 2<<20) + `"}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			response := post(t, handlerWithoutDatabase(nil), "/sync/trips", c.body)

			require.Equal(t, http.StatusBadRequest, response.Code)
			require.Contains(t, response.Body.String(), `"code":"invalid_body"`)
		})
	}
}

func TestSyncTripsRejectsMoreThanAThousandTrips_D10(t *testing.T) {
	body := `{"trips": [` + strings.TrimSuffix(strings.Repeat(`{},`, 1001), ",") + `]}`

	response := post(t, handlerWithoutDatabase(nil), "/sync/trips", body)

	require.Equal(t, http.StatusBadRequest, response.Code)
	require.JSONEq(t, `{"error": {
	  "code": "too_many_trips",
	  "message": "o lote aceita no máximo 1000 viagens",
	  "details": {"max": 1000, "received": 1001}
	}}`, response.Body.String())
}

func TestSyncTripsHidesUnexpectedErrors_D25(t *testing.T) {
	response := post(t, handlerWithoutDatabase(failingService{}), "/sync/trips", `{"trips": []}`)

	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error": {"code": "internal_error", "message": "erro interno"}}`, response.Body.String())
}
