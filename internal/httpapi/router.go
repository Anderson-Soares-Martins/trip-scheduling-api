package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/service"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Service interface {
	SyncTrips(ctx context.Context, inputs []domain.TripInput) (service.SyncReport, error)
	AllocateTrip(ctx context.Context, externalID, registration, prefix string) (domain.TripView, error)
	CancelTrip(ctx context.Context, externalID string) (domain.TripView, error)
	DailySchedule(ctx context.Context, garageCode string, date time.Time) ([]domain.TripView, error)
	ExportSchedule(ctx context.Context, garageCode string, date time.Time) ([]byte, error)
}

type Dependencies struct {
	DB      Pinger
	Service Service
	Logger  *slog.Logger
}

func NewHandler(deps Dependencies) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz(deps.DB, deps.Logger))
	mux.HandleFunc("POST /sync/trips", syncTrips(deps.Service, deps.Logger))
	mux.HandleFunc("POST /trips/{id}/allocate", allocateTrip(deps.Service, deps.Logger))
	mux.HandleFunc("POST /trips/{id}/cancel", cancelTrip(deps.Service, deps.Logger))
	mux.HandleFunc("GET /garages/{code}/daily-schedule", dailySchedule(deps.Service, deps.Logger))
	mux.HandleFunc("GET /garages/{code}/export", exportSchedule(deps.Service, deps.Logger))
	return withErrorEnvelope(mux)
}

func withErrorEnvelope(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallback, pattern := mux.Handler(r)
		if pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		probe := &statusProbe{header: http.Header{}}
		fallback.ServeHTTP(probe, r)
		switch probe.status {
		case http.StatusNotFound:
			writeError(w, http.StatusNotFound, "route_not_found",
				fmt.Sprintf("rota %s %s não existe", r.Method, r.URL.Path), nil)
		case http.StatusMethodNotAllowed:
			allowed := probe.header.Get("Allow")
			w.Header().Set("Allow", allowed)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed",
				fmt.Sprintf("método %s não é aceito nesta rota; use %s", r.Method, allowed), nil)
		default:
			mux.ServeHTTP(w, r)
		}
	})
}

type statusProbe struct {
	header http.Header
	status int
}

func (p *statusProbe) Header() http.Header {
	return p.header
}

func (p *statusProbe) WriteHeader(status int) {
	if p.status == 0 {
		p.status = status
	}
}

func (p *statusProbe) Write(body []byte) (int, error) {
	p.WriteHeader(http.StatusOK)
	return len(body), nil
}
