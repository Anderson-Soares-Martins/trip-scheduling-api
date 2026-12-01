package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/clock"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/service"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func (f fixture) cancelAt(t *testing.T, externalID string, at time.Time) domain.TripView {
	t.Helper()
	view, err := service.New(store.New(f.pool), clock.Fixed{T: at}, 8*time.Hour).CancelTrip(t.Context(), externalID)
	require.NoError(t, err)
	return view
}

func TestCancelTripReleasesAllocationAndKeepsTheTripAsCancelled_D13_D29(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	view, err := f.svc.CancelTrip(t.Context(), "V001")

	require.NoError(t, err)
	require.Equal(t, "V001", view.ExternalID)
	require.Equal(t, domain.StatusCancelled, view.Status)
	require.Equal(t, "cancelled", view.AllocationStatus())
	require.Nil(t, view.Allocation)
	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, "cancelled", row.Status)
	require.Equal(t, &now, row.CancelledAt)
	require.Equal(t, testutil.DefaultSourceUpdatedAt, row.SourceUpdatedAt)
	requireUnallocated(t, row)
}

func TestCancelTripFreesTheDriverAndVehicleForAnOverlappingTrip(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T10:00:00", "2026-12-01T14:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))
	requireDomainError(t, f.allocateTrip(t, "V002", "12345", "40512"),
		domain.KindConflict, "driver_conflict", map[string]string{"conflicting_trip": "V001"})

	f.cancelAt(t, "V001", now)

	require.NoError(t, f.allocateTrip(t, "V002", "12345", "40512"))
}

func TestCancelTripTwiceKeepsTheFirstCancellation_D13(t *testing.T) {
	f := newFixture(t)
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.cancelAt(t, "V001", now.Add(-time.Hour))
	before := testutil.DumpTrips(t, f.pool)

	view := f.cancelAt(t, "V001", now)

	require.Equal(t, domain.StatusCancelled, view.Status)
	require.Equal(t, before, testutil.DumpTrips(t, f.pool))
}

func TestAllocateAfterCancelIsTripCancelled(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.cancelAt(t, "V001", now)

	err := f.allocateTrip(t, "V001", "12345", "40512")

	requireDomainError(t, err, domain.KindConflict, "trip_cancelled", nil)
}

func TestCancelUnknownTripIsTripNotFound(t *testing.T) {
	f := newFixture(t)

	_, err := f.svc.CancelTrip(t.Context(), "V999")

	requireDomainError(t, err, domain.KindNotFound, "trip_not_found", nil)
}

func TestSyncResendOfTheSameVersionKeepsLocalCancellation_D13(t *testing.T) {
	f := newFixture(t)
	f.sync(t, tripInput("V001"))
	f.cancelAt(t, "V001", now)

	report := f.sync(t, tripInput("V001"))

	require.Equal(t, []string{"ignored:same_version"}, outcomes(report))
	require.Equal(t, "cancelled", testutil.LoadTrip(t, f.pool, "V001").Status)
}
