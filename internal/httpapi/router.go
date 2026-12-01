package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"escala-viagens/internal/domain"
	"escala-viagens/internal/service"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Service interface {
	SyncTrips(ctx context.Context, inputs []domain.TripInput) (service.SyncReport, error)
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
	return mux
}
