package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
)

const maxAllocationAttempts = 5

func (s *Service) AllocateTrip(ctx context.Context, externalID, registration, prefix string) (domain.TripView, error) {
	if err := domain.ValidateAllocationRequest(registration, prefix); err != nil {
		return domain.TripView{}, err
	}
	if !domain.IsWellFormedExternalID(externalID) {
		return domain.TripView{}, domain.ErrTripNotFound(externalID)
	}

	var (
		view domain.TripView
		err  error
	)
	for range maxAllocationAttempts {
		view, err = s.tryAllocation(ctx, externalID, registration, prefix)
		if !store.IsDeadlock(err) {
			return view, err
		}
	}
	return domain.TripView{}, fmt.Errorf("allocate trip %s: deadlocked in all %d attempts: %w", externalID, maxAllocationAttempts, err)
}

func (s *Service) tryAllocation(ctx context.Context, externalID, registration, prefix string) (domain.TripView, error) {
	var (
		view       domain.TripView
		allocation store.Allocation
	)
	err := s.store.InTx(ctx, func(tx store.Tx) error {
		trip, found, err := tx.FindTripForUpdate(ctx, externalID)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrTripNotFound(externalID)
		}
		if trip.Trip.Status == domain.StatusCancelled {
			return domain.ErrTripCancelled(externalID)
		}

		driver, found, err := tx.LockDriverByRegistration(ctx, registration)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrDriverNotFound(registration)
		}
		vehicle, found, err := tx.LockVehicleByPrefix(ctx, prefix)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrVehicleNotFound(prefix)
		}
		if driver.GarageID != trip.Trip.GarageID {
			return domain.ErrDriverGarageMismatch(registration)
		}
		if vehicle.GarageID != trip.Trip.GarageID {
			return domain.ErrVehicleGarageMismatch(prefix)
		}

		allocation = store.Allocation{
			TripID:      trip.ID,
			DriverID:    driver.ID,
			VehicleID:   vehicle.ID,
			Departure:   trip.Trip.Departure,
			Arrival:     trip.Trip.Arrival,
			RestUntil:   trip.Trip.Arrival.Add(s.minRest),
			AllocatedAt: s.clock.Now(),
		}
		if err := tx.AllocateTrip(ctx, allocation); err != nil {
			return err
		}
		view, err = tx.LoadTripView(ctx, trip.ID)
		return err
	})

	switch {
	case errors.Is(err, store.ErrVehicleOverlap):
		return domain.TripView{}, domain.ErrVehicleConflict(prefix)
	case errors.Is(err, store.ErrDriverOverlap):
		return domain.TripView{}, s.classifyDriverOverlap(ctx, registration, allocation)
	case err != nil:
		return domain.TripView{}, err
	}
	return view, nil
}

func (s *Service) classifyDriverOverlap(ctx context.Context, registration string, allocation store.Allocation) error {
	conflict, found, err := s.store.FindDriverConflict(ctx, allocation)
	switch {
	case err != nil:
		return err
	case !found:
		return domain.ErrDriverConflict(registration, "")
	case conflict.Overlaps:
		return domain.ErrDriverConflict(registration, conflict.ExternalID)
	default:
		return domain.ErrDriverRestViolation(registration, conflict.ExternalID)
	}
}
