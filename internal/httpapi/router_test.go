package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func TestUnknownRouteAnswersWithTheErrorEnvelope(t *testing.T) {
	response := get(t, handlerWithoutDatabase(failingService{}), "/trips")

	require.Equal(t, http.StatusNotFound, response.Code)
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"error": {"code": "route_not_found", "message": "rota GET /trips não existe"}}`, response.Body.String())
}

func TestWrongMethodAnswersWithTheErrorEnvelopeAndAllowHeader(t *testing.T) {
	response := get(t, handlerWithoutDatabase(failingService{}), "/trips/V20261201001/cancel")

	require.Equal(t, http.StatusMethodNotAllowed, response.Code)
	require.Equal(t, "POST", response.Header().Get("Allow"))
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"error": {"code": "method_not_allowed", "message": "método GET não é aceito nesta rota; use POST"}}`, response.Body.String())
}

func TestHeadAndUncleanPathsKeepTheMuxBehavior(t *testing.T) {
	handler := handlerWithoutDatabase(failingService{})

	head := httptest.NewRecorder()
	handler.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/healthz", nil))
	unclean := get(t, handler, "//healthz")

	require.Equal(t, http.StatusOK, head.Code)
	require.Equal(t, http.StatusTemporaryRedirect, unclean.Code)
	require.Equal(t, "/healthz", unclean.Header().Get("Location"))
}

func TestMalformedIdentifierInURLIsNotFound_D22(t *testing.T) {
	cases := []struct {
		name   string
		method string
		target string
		body   string
		want   string
	}{
		{
			"cancel with null byte", http.MethodPost, "/trips/V%00/cancel", "",
			`{"error": {"code": "trip_not_found", "message": "viagem V\u0000 não existe"}}`,
		},
		{
			"allocate with invalid UTF-8", http.MethodPost, "/trips/V%FF/allocate",
			`{"driver_registration": "12345", "vehicle_prefix": "40512"}`,
			`{"error": {"code": "trip_not_found", "message": "viagem V� não existe"}}`,
		},
		{
			"daily schedule with invalid UTF-8", http.MethodGet, "/garages/G%FF/daily-schedule?date=2026-12-01", "",
			`{"error": {"code": "garage_not_found", "message": "garagem G� não existe"}}`,
		},
		{
			"export with null byte", http.MethodGet, "/garages/G%00/export?date=2026-12-01", "",
			`{"error": {"code": "garage_not_found", "message": "garagem G\u0000 não existe"}}`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handler, pool := newAPI(t)
			testutil.Reseed(t, pool)

			response := send(t, handler, c.method, c.target, c.body)

			require.Equal(t, http.StatusNotFound, response.Code, response.Body.String())
			require.JSONEq(t, c.want, response.Body.String())
		})
	}
}

func TestMalformedIdentifierInURLKeepsTheValidationOrder_D22_D30(t *testing.T) {
	handler, pool := newAPI(t)
	testutil.Reseed(t, pool)

	allocation := post(t, handler, "/trips/V%FF/allocate", `{"driver_registration": "12A45", "vehicle_prefix": "40512"}`)
	schedule := get(t, handler, "/garages/G%FF/daily-schedule?date=tomorrow")

	require.Equal(t, http.StatusUnprocessableEntity, allocation.Code)
	require.JSONEq(t, `{"error": {"code": "invalid_body", "message": "matrícula ou prefixo em formato inválido",
	  "details": {"driver_registration": "obrigatória, com 1 a 8 dígitos"}}}`, allocation.Body.String())
	require.Equal(t, http.StatusBadRequest, schedule.Code)
	require.JSONEq(t, `{"error": {"code": "invalid_date", "message": "data inválida: use o formato AAAA-MM-DD"}}`, schedule.Body.String())
}

func send(t *testing.T, handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	if method == http.MethodGet {
		return get(t, handler, target)
	}
	return post(t, handler, target, body)
}
