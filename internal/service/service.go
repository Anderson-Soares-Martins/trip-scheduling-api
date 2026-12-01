package service

import (
	"time"

	"escala-viagens/internal/clock"
	"escala-viagens/internal/store"
)

type Service struct {
	store   *store.Store
	clock   clock.Clock
	minRest time.Duration
}

func New(store *store.Store, clock clock.Clock, minRest time.Duration) *Service {
	return &Service{store: store, clock: clock, minRest: minRest}
}
