package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

var december1 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func (f fixture) insertTripFrom(t *testing.T, externalID, origin, departure, arrival string) {
	t.Helper()
	testutil.InsertTrip(t, f.pool, testutil.Trip{
		ExternalID: externalID, Garage: f.garage, Origin: origin, Destination: "GYN",
		Departure: departure, Arrival: arrival,
	})
}

func (f fixture) dailySchedule(t *testing.T, garageCode string, date time.Time) []domain.TripView {
	t.Helper()
	views, err := f.svc.DailySchedule(t.Context(), garageCode, date)
	require.NoError(t, err)
	return views
}

func externalIDs(views []domain.TripView) []string {
	ids := make([]string, 0, len(views))
	for _, view := range views {
		ids = append(ids, view.ExternalID)
	}
	return ids
}

func TestDailyScheduleOrdersByDepartureInstantThenExternalID_D14(t *testing.T) {
	f := newFixture(t)
	f.insertTripFrom(t, "V001", "MAO", "2026-12-01T09:00:00", "2026-12-01T15:00:00")
	f.insertTripFrom(t, "V002", "BSB", "2026-12-01T09:30:00", "2026-12-01T13:00:00")
	f.insertTripFrom(t, "V006", "MAO", "2026-12-01T06:00:00", "2026-12-01T12:00:00")
	f.insertTripFrom(t, "V005", "BSB", "2026-12-01T07:00:00", "2026-12-01T10:30:00")
	f.insertTripFrom(t, "V004", "BSB", "2026-12-01T07:00:00", "2026-12-01T10:30:00")
	f.insertTripFrom(t, "V003", "CBA", "2026-12-01T06:00:00", "2026-12-01T18:00:00")

	views := f.dailySchedule(t, "GAR01", december1)

	require.Equal(t, []string{"V003", "V004", "V005", "V006", "V002", "V001"}, externalIDs(views))
}

func TestDailyScheduleSelectsTheDayInTheOriginTimezone_D02(t *testing.T) {
	f := newFixture(t)
	f.insertTripFrom(t, "V001", "CBA", "2026-12-01T23:30:00", "2026-12-02T15:00:00")
	f.insertTripFrom(t, "V002", "BSB", "2026-12-02T00:00:00", "2026-12-02T03:30:00")
	f.insertTripFrom(t, "V003", "BSB", "2026-12-01T22:00:00", "2026-12-02T06:00:00")
	f.insertTripFrom(t, "V004", "BSB", "2026-11-30T23:59:59", "2026-12-01T03:30:00")

	require.Equal(t, []string{"V003", "V001"}, externalIDs(f.dailySchedule(t, "GAR01", december1)))
	require.Equal(t, []string{"V002"}, externalIDs(f.dailySchedule(t, "GAR01", december1.AddDate(0, 0, 1))))
}

func TestDailyScheduleIncludesCancelledTripsAndOnlyTheGarageTrips_D14(t *testing.T) {
	f := newFixture(t)
	other := testutil.InsertGarage(t, f.pool, "GAR02")
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T09:00:00", "2026-12-01T13:00:00")
	f.insertTrip(t, "V003", "2026-12-01T10:00:00", "2026-12-01T14:00:00")
	testutil.InsertTrip(t, f.pool, testutil.Trip{
		ExternalID: "V101", Garage: other, Origin: "BSB", Destination: "GYN",
		Departure: "2026-12-01T08:30:00", Arrival: "2026-12-01T12:00:00",
	})
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))
	f.cancelAt(t, "V003", now)

	views := f.dailySchedule(t, "GAR01", december1)

	require.Equal(t, []string{"V001", "V002", "V003"}, externalIDs(views))
	require.Equal(t, "allocated", views[0].AllocationStatus())
	require.Equal(t, &domain.AllocationView{DriverRegistration: "12345", DriverName: "Driver 12345", VehiclePrefix: "40512"}, views[0].Allocation)
	require.Equal(t, "pending", views[1].AllocationStatus())
	require.Nil(t, views[1].Allocation)
	require.Equal(t, "cancelled", views[2].AllocationStatus())
	require.Nil(t, views[2].Allocation)
}

func TestDailyScheduleOfADayWithoutTripsIsEmpty(t *testing.T) {
	f := newFixture(t)
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")

	views := f.dailySchedule(t, "GAR01", december1.AddDate(0, 0, 3))

	require.NotNil(t, views)
	require.Empty(t, views)
}

func TestDailyScheduleOfUnknownGarageIsGarageNotFound(t *testing.T) {
	f := newFixture(t)

	_, err := f.svc.DailySchedule(t.Context(), "GAR99", december1)

	requireDomainError(t, err, domain.KindNotFound, "garage_not_found", nil)
}
