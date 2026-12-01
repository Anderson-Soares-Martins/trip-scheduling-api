package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
)

type SyncOutcome string

const (
	OutcomeCreated SyncOutcome = "created"
	OutcomeUpdated SyncOutcome = "updated"
	OutcomeIgnored SyncOutcome = "ignored"
	OutcomeFailed  SyncOutcome = "failed"
)

type IgnoreReason string

const (
	ReasonStale       IgnoreReason = "stale"
	ReasonSameVersion IgnoreReason = "same_version"
)

type SyncItemResult struct {
	Index             int
	ExternalID        string
	Outcome           SyncOutcome
	Reason            IgnoreReason
	AllocationRemoved bool
	Errors            []domain.FieldError
}

type SyncSummary struct {
	Received int
	Created  int
	Updated  int
	Ignored  int
	Failed   int
}

type SyncReport struct {
	Summary SyncSummary
	Results []SyncItemResult
}

const maxLookupAttempts = 2

func (s *Service) SyncTrips(ctx context.Context, inputs []domain.TripInput) (SyncReport, error) {
	refs, err := s.store.LoadReferences(ctx)
	if err != nil {
		return SyncReport{}, err
	}

	report := SyncReport{
		Summary: SyncSummary{Received: len(inputs)},
		Results: make([]SyncItemResult, 0, len(inputs)),
	}
	for index, input := range inputs {
		result, err := s.syncTrip(ctx, input, refs)
		if err != nil {
			return SyncReport{}, fmt.Errorf("sync item %d (%s): %w", index, input.ExternalID, err)
		}
		result.Index = index
		result.ExternalID = input.ExternalID
		report.add(result)
	}
	return report, nil
}

func (r *SyncReport) add(result SyncItemResult) {
	r.Results = append(r.Results, result)
	switch result.Outcome {
	case OutcomeCreated:
		r.Summary.Created++
	case OutcomeUpdated:
		r.Summary.Updated++
	case OutcomeIgnored:
		r.Summary.Ignored++
	case OutcomeFailed:
		r.Summary.Failed++
	}
}

func (s *Service) syncTrip(ctx context.Context, input domain.TripInput, refs domain.References) (SyncItemResult, error) {
	trip, errs := domain.ValidateTrip(input, refs)
	if len(errs) > 0 {
		return SyncItemResult{Outcome: OutcomeFailed, Errors: errs}, nil
	}

	var result SyncItemResult
	err := s.store.InTx(ctx, func(tx store.Tx) error {
		var err error
		result, err = s.applyVersion(ctx, tx, trip)
		return err
	})
	return result, err
}

func (s *Service) applyVersion(ctx context.Context, tx store.Tx, trip domain.Trip) (SyncItemResult, error) {
	for range maxLookupAttempts {
		stored, found, err := tx.FindTripForUpdate(ctx, trip.ExternalID)
		if err != nil {
			return SyncItemResult{}, err
		}
		if found {
			return s.updateIfNewer(ctx, tx, stored, trip)
		}

		inserted, err := tx.InsertTripIfAbsent(ctx, trip, s.cancelledAt(nil, trip.Status))
		if err != nil {
			return SyncItemResult{}, err
		}
		if inserted {
			return SyncItemResult{Outcome: OutcomeCreated}, nil
		}
	}
	return SyncItemResult{}, fmt.Errorf("trip %s conflicted on insert but was not found afterwards", trip.ExternalID)
}

func (s *Service) updateIfNewer(ctx context.Context, tx store.Tx, stored store.StoredTrip, incoming domain.Trip) (SyncItemResult, error) {
	switch {
	case incoming.SourceUpdatedAt.Before(stored.Trip.SourceUpdatedAt):
		return SyncItemResult{Outcome: OutcomeIgnored, Reason: ReasonStale}, nil
	case incoming.SourceUpdatedAt.Equal(stored.Trip.SourceUpdatedAt):
		return SyncItemResult{Outcome: OutcomeIgnored, Reason: ReasonSameVersion}, nil
	}

	removeAllocation := stored.Allocated &&
		(incoming.Status == domain.StatusCancelled || scheduleChanged(stored.Trip, incoming))
	cancelledAt := s.cancelledAt(stored.CancelledAt, incoming.Status)
	if err := tx.UpdateTrip(ctx, stored.ID, incoming, cancelledAt, removeAllocation); err != nil {
		return SyncItemResult{}, err
	}
	return SyncItemResult{Outcome: OutcomeUpdated, AllocationRemoved: removeAllocation}, nil
}

func scheduleChanged(stored, incoming domain.Trip) bool {
	return !stored.Departure.Equal(incoming.Departure) ||
		!stored.Arrival.Equal(incoming.Arrival) ||
		stored.Origin != incoming.Origin ||
		stored.Destination != incoming.Destination ||
		stored.GarageID != incoming.GarageID
}

func (s *Service) cancelledAt(previous *time.Time, status domain.Status) *time.Time {
	if status != domain.StatusCancelled {
		return nil
	}
	if previous != nil {
		return previous
	}
	now := s.clock.Now()
	return &now
}
