package httpapi_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/httpapi"
)

func TestHealthzReturnsOKWhenDatabaseAnswersPing(t *testing.T) {
	handler := handlerWithoutDatabase(nil)

	response := get(t, handler, "/healthz")

	require.Equal(t, http.StatusOK, response.Code)
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"status":"ok"}`, response.Body.String())
}

func TestHealthzReturnsServiceUnavailableInErrorFormatWhenPingFails_D23(t *testing.T) {
	handler := httpapi.NewHandler(httpapi.Dependencies{
		DB:     pingerFunc(func(context.Context) error { return errors.New("connection refused") }),
		Logger: logger,
	})

	response := get(t, handler, "/healthz")

	require.Equal(t, http.StatusServiceUnavailable, response.Code)
	require.Equal(t, "application/json; charset=utf-8", response.Header().Get("Content-Type"))
	require.JSONEq(t, `{"error":{"code":"database_unavailable","message":"banco de dados indisponível"}}`, response.Body.String())
}
