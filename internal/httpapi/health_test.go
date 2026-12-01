package httpapi_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"escala-viagens/internal/httpapi"
)

type pingerFunc func(context.Context) error

func (f pingerFunc) Ping(ctx context.Context) error { return f(ctx) }

func get(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	return recorder
}

func TestHealthzReturnsOKWhenDatabaseAnswersPing(t *testing.T) {
	handler := httpapi.NewHandler(pingerFunc(func(context.Context) error { return nil }), slog.New(slog.DiscardHandler))

	response := get(t, handler, "/healthz")

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"status":"ok"}`, response.Body.String())
}

func TestHealthzReturnsServiceUnavailableInErrorFormatWhenPingFails(t *testing.T) {
	handler := httpapi.NewHandler(pingerFunc(func(context.Context) error { return errors.New("connection refused") }), slog.New(slog.DiscardHandler))

	response := get(t, handler, "/healthz")

	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"error":{"code":"database_unavailable","message":"banco de dados indisponível"}}`, response.Body.String())
}
