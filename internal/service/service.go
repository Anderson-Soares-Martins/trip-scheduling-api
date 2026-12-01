package service

import (
	"time"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/clock"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
)

type Service struct {
	store   *store.Store
	clock   clock.Clock
	minRest time.Duration
}

func New(store *store.Store, clock clock.Clock, minRest time.Duration) *Service {
	return &Service{store: store, clock: clock, minRest: minRest}
}
