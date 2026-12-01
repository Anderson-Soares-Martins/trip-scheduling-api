package service

import (
	"context"

	"escala-viagens/internal/domain"
	"escala-viagens/internal/store"
)

func (s *Service) CancelTrip(ctx context.Context, externalID string) (domain.TripView, error) {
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
