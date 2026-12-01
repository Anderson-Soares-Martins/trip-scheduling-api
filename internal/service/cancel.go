package service

import (
	"context"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
)

func (s *Service) CancelTrip(ctx context.Context, externalID string) (domain.TripView, error) {
	if !domain.IsWellFormedExternalID(externalID) {
		return domain.TripView{}, domain.ErrTripNotFound(externalID)
	}

	var view domain.TripView
	err := s.store.InTx(ctx, func(tx store.Tx) error {
		trip, found, err := tx.FindTripForUpdate(ctx, externalID)
		if err != nil {
			return err
		}
		if !found {
			return domain.ErrTripNotFound(externalID)
		}
		if trip.Trip.Status != domain.StatusCancelled {
			if err := tx.CancelTrip(ctx, trip.ID, s.clock.Now()); err != nil {
				return err
			}
		}
		view, err = tx.LoadTripView(ctx, trip.ID)
		return err
	})
	if err != nil {
		return domain.TripView{}, err
	}
	return view, nil
}
