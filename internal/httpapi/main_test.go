package httpapi_test

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/clock"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/httpapi"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/service"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func TestMain(m *testing.M) {
	os.Exit(testutil.Main(m))
}

var (
	now    = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	logger = slog.New(slog.DiscardHandler)
)

type pingerFunc func(context.Context) error

func (f pingerFunc) Ping(ctx context.Context) error { return f(ctx) }

type failingService struct{}

func (failingService) SyncTrips(context.Context, []domain.TripInput) (service.SyncReport, error) {
	return service.SyncReport{}, errors.New("connection reset by peer")
}

func (failingService) AllocateTrip(context.Context, string, string, string) (domain.TripView, error) {
	return domain.TripView{}, errors.New("connection reset by peer")
}

func (failingService) CancelTrip(context.Context, string) (domain.TripView, error) {
	return domain.TripView{}, errors.New("connection reset by peer")
}

func (failingService) DailySchedule(context.Context, string, time.Time) ([]domain.TripView, error) {
	return nil, errors.New("connection reset by peer")
}

func (failingService) ExportSchedule(context.Context, string, time.Time) ([]byte, error) {
	return nil, errors.New("connection reset by peer")
}

func newAPI(t *testing.T) (http.Handler, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.DB(t)
	svc := service.New(store.New(pool), clock.Fixed{T: now}, 8*time.Hour)
	return httpapi.NewHandler(httpapi.Dependencies{DB: pool, Service: svc, Logger: logger}), pool
}

func handlerWithoutDatabase(svc httpapi.Service) http.Handler {
	return httpapi.NewHandler(httpapi.Dependencies{
		DB:      pingerFunc(func(context.Context) error { return nil }),
		Service: svc,
		Logger:  logger,
	})
}

func get(t *testing.T, handler http.Handler, target string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
	return recorder
}

func post(t *testing.T, handler http.Handler, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, target, strings.NewReader(body)))
	return recorder
}
