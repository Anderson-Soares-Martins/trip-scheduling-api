package service_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/clock"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/service"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func (f fixture) insertTrip(t *testing.T, externalID, departure, arrival string) {
	t.Helper()
	testutil.InsertTrip(t, f.pool, testutil.Trip{
		ExternalID:  externalID,
		Garage:      f.garage,
		Origin:      "BSB",
		Destination: "GYN",
		Departure:   departure,
		Arrival:     arrival,
	})
}

func (f fixture) allocateTrip(t *testing.T, externalID, registration, prefix string) error {
	t.Helper()
	_, err := f.svc.AllocateTrip(t.Context(), externalID, registration, prefix)
	return err
}

func requireDomainError(t *testing.T, err error, kind domain.ErrorKind, code string, details map[string]string) {
	t.Helper()
	var domainErr *domain.Error
	require.ErrorAs(t, err, &domainErr)
	require.Equal(t, kind, domainErr.Kind)
	require.Equal(t, code, domainErr.Code)
	require.Equal(t, details, domainErr.Details)
}

func TestAllocateTripReturnsTheTripInScheduleFormat_D15(t *testing.T) {
	f := newFixture(t)
	driver := testutil.InsertDriver(t, f.pool, f.garage, "12345")
	vehicle := testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	testutil.InsertTrip(t, f.pool, testutil.Trip{
		ExternalID: "V001", Garage: f.garage, LineCode: "L1020", Origin: "CBA", Destination: "GYN",
		Departure: "2026-12-01T20:00:00", Arrival: "2026-12-02T11:00:00",
	})

	view, err := f.svc.AllocateTrip(t.Context(), "V001", "12345", "40512")

	require.NoError(t, err)
	require.Equal(t, "V001", view.ExternalID)
	require.Equal(t, "L1020", view.LineCode)
	require.Equal(t, []string{"CBA", "Cuiabá", "GYN", "Goiânia"},
		[]string{view.Origin.Code, view.Origin.City, view.Destination.Code, view.Destination.City})
	require.Equal(t, "2026-12-01T20:00:00-04:00", view.LocalDeparture().Format(time.RFC3339))
	require.Equal(t, "2026-12-02T11:00:00-03:00", view.LocalArrival().Format(time.RFC3339))
	require.Equal(t, domain.StatusScheduled, view.Status)
	require.Equal(t, "allocated", view.AllocationStatus())
	require.Equal(t, &domain.AllocationView{DriverRegistration: "12345", DriverName: "Driver 12345", VehiclePrefix: "40512"}, view.Allocation)

	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, &driver.ID, row.DriverID)
	require.Equal(t, &vehicle.ID, row.VehicleID)
	require.Equal(t, time.Date(2026, 12, 2, 22, 0, 0, 0, time.UTC), *row.RestUntil)
	require.Equal(t, now, *row.AllocatedAt)
}

func TestAllocateDriverOnOverlappingTripsIsDriverConflict_D05(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	testutil.InsertVehicle(t, f.pool, f.garage, "40513")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T10:00:00", "2026-12-01T14:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	err := f.allocateTrip(t, "V002", "12345", "40513")

	requireDomainError(t, err, domain.KindConflict, "driver_conflict", map[string]string{"conflicting_trip": "V001"})
	require.Nil(t, testutil.LoadTrip(t, f.pool, "V002").DriverID)
}

func TestAllocateVehicleOnOverlappingTripsIsVehicleConflict_D05(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertDriver(t, f.pool, f.garage, "23456")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T11:59:00", "2026-12-01T14:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	err := f.allocateTrip(t, "V002", "23456", "40512")

	requireDomainError(t, err, domain.KindConflict, "vehicle_conflict", nil)
}

func TestAllocateVehicleMayDepartAtTheInstantItArrives_D07(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertDriver(t, f.pool, f.garage, "23456")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T12:00:00", "2026-12-01T14:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	require.NoError(t, f.allocateTrip(t, "V002", "23456", "40512"))
}

func TestAllocateDriverRestBetweenTrips_D06_D07(t *testing.T) {
	cases := []struct {
		name      string
		departure string
		arrival   string
		code      string
	}{
		{"rest of 7h59 after the allocated trip", "2026-12-01T19:59:00", "2026-12-01T22:00:00", "driver_rest_violation"},
		{"rest of exactly 8h after the allocated trip", "2026-12-01T20:00:00", "2026-12-01T22:00:00", ""},
		{"new trip ends 7h30 before the allocated trip", "2026-11-30T20:00:00", "2026-12-01T00:30:00", "driver_rest_violation"},
		{"new trip ends exactly 8h before the allocated trip", "2026-11-30T20:00:00", "2026-12-01T00:00:00", ""},
		{"new trip overlaps the allocated trip", "2026-12-01T11:00:00", "2026-12-01T13:00:00", "driver_conflict"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			testutil.InsertDriver(t, f.pool, f.garage, "12345")
			testutil.InsertVehicle(t, f.pool, f.garage, "40512")
			testutil.InsertVehicle(t, f.pool, f.garage, "40513")
			f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
			f.insertTrip(t, "V002", c.departure, c.arrival)
			require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

			err := f.allocateTrip(t, "V002", "12345", "40513")

			if c.code == "" {
				require.NoError(t, err)
				return
			}
			requireDomainError(t, err, domain.KindConflict, c.code, map[string]string{"conflicting_trip": "V001"})
		})
	}
}

func TestAllocateUsesConfiguredMinRest_D06(t *testing.T) {
	f := newFixture(t)
	f.svc = service.New(store.New(f.pool), clock.Fixed{T: now}, 2*time.Hour)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	testutil.InsertVehicle(t, f.pool, f.garage, "40513")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T15:00:00", "2026-12-01T17:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	require.NoError(t, f.allocateTrip(t, "V002", "12345", "40513"))
	require.Equal(t, time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC), *testutil.LoadTrip(t, f.pool, "V002").RestUntil)
}

func TestReallocateSwapsDriverAndVehicleAndFreesThePreviousOnes(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	newDriver := testutil.InsertDriver(t, f.pool, f.garage, "23456")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	newVehicle := testutil.InsertVehicle(t, f.pool, f.garage, "40513")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTrip(t, "V002", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	require.NoError(t, f.allocateTrip(t, "V001", "23456", "40513"))
	require.NoError(t, f.allocateTrip(t, "V002", "12345", "40512"))

	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, &newDriver.ID, row.DriverID)
	require.Equal(t, &newVehicle.ID, row.VehicleID)
}

func TestAllocateSameAllocationAgainSucceedsWithoutTouchingTheRow_D27(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))
	before := testutil.DumpTrips(t, f.pool)

	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	require.Equal(t, before, testutil.DumpTrips(t, f.pool))
}

func TestAllocateRejectsInvalidRequests_D08_D22(t *testing.T) {
	cases := []struct {
		name         string
		externalID   string
		registration string
		prefix       string
		kind         domain.ErrorKind
		code         string
	}{
		{"unknown trip", "V999", "12345", "40512", domain.KindNotFound, "trip_not_found"},
		{"cancelled trip", "V002", "12345", "40512", domain.KindConflict, "trip_cancelled"},
		{"unknown driver", "V001", "99999", "40512", domain.KindInvalid, "driver_not_found"},
		{"unknown vehicle", "V001", "12345", "99999", domain.KindInvalid, "vehicle_not_found"},
		{"driver from another garage", "V001", "45678", "40512", domain.KindInvalid, "driver_garage_mismatch"},
		{"vehicle from another garage", "V001", "12345", "50101", domain.KindInvalid, "vehicle_garage_mismatch"},
		{"registration with letters", "V001", "12A45", "40512", domain.KindInvalid, "invalid_body"},
		{"lowercase prefix", "V001", "12345", "abc", domain.KindInvalid, "invalid_body"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			otherGarage := testutil.InsertGarage(t, f.pool, "GAR02")
			testutil.InsertDriver(t, f.pool, f.garage, "12345")
			testutil.InsertDriver(t, f.pool, otherGarage, "45678")
			testutil.InsertVehicle(t, f.pool, f.garage, "40512")
			testutil.InsertVehicle(t, f.pool, otherGarage, "50101")
			f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
			f.insertTrip(t, "V002", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
			f.cancelAt(t, "V002", now)
			before := testutil.DumpTrips(t, f.pool)

			err := f.allocateTrip(t, c.externalID, c.registration, c.prefix)

			var domainErr *domain.Error
			require.ErrorAs(t, err, &domainErr)
			require.Equal(t, c.kind, domainErr.Kind)
			require.Equal(t, c.code, domainErr.Code)
			require.Equal(t, before, testutil.DumpTrips(t, f.pool))
		})
	}
}

const concurrentAllocations = 10

func allocateConcurrently(f fixture, t *testing.T, allocation func(i int) (externalID, registration, prefix string)) map[string]int {
	t.Helper()
	errs := make([]error, concurrentAllocations)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range concurrentAllocations {
		externalID, registration, prefix := allocation(i)
		wg.Go(func() {
			<-start
			_, errs[i] = f.svc.AllocateTrip(t.Context(), externalID, registration, prefix)
		})
	}
	close(start)
	wg.Wait()

	outcomes := map[string]int{}
	for _, err := range errs {
		var domainErr *domain.Error
		switch {
		case err == nil:
			outcomes["ok"]++
		case errors.As(err, &domainErr) && domainErr.Kind == domain.KindConflict:
			outcomes[domainErr.Code]++
		default:
			outcomes[err.Error()]++
		}
	}
	return outcomes
}

func (f fixture) countTripsAllocatedTo(t *testing.T, column string, id int64) int {
	t.Helper()
	var count int
	require.NoError(t, f.pool.QueryRow(t.Context(),
		fmt.Sprintf(`SELECT count(*) FROM trips WHERE %s = $1`, column), id).Scan(&count))
	return count
}

func TestAllocateConcurrentSameDriverOnOverlappingTripsHasOneWinner_D05_D28(t *testing.T) {
	f := newFixture(t)
	driver := testutil.InsertDriver(t, f.pool, f.garage, "12345")
	for i := range concurrentAllocations {
		testutil.InsertVehicle(t, f.pool, f.garage, fmt.Sprintf("V%02d", i))
		f.insertTrip(t, fmt.Sprintf("V%03d", i), "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	}

	outcomes := allocateConcurrently(f, t, func(i int) (string, string, string) {
		return fmt.Sprintf("V%03d", i), "12345", fmt.Sprintf("V%02d", i)
	})

	require.Equal(t, map[string]int{"ok": 1, "driver_conflict": concurrentAllocations - 1}, outcomes)
	require.Equal(t, 1, f.countTripsAllocatedTo(t, "driver_id", driver.ID))
}

func TestAllocateConcurrentSameVehicleOnOverlappingTripsHasOneWinner_D05_D28(t *testing.T) {
	f := newFixture(t)
	vehicle := testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	for i := range concurrentAllocations {
		testutil.InsertDriver(t, f.pool, f.garage, fmt.Sprintf("100%02d", i))
		f.insertTrip(t, fmt.Sprintf("V%03d", i), "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	}

	outcomes := allocateConcurrently(f, t, func(i int) (string, string, string) {
		return fmt.Sprintf("V%03d", i), fmt.Sprintf("100%02d", i), "40512"
	})

	require.Equal(t, map[string]int{"ok": 1, "vehicle_conflict": concurrentAllocations - 1}, outcomes)
	require.Equal(t, 1, f.countTripsAllocatedTo(t, "vehicle_id", vehicle.ID))
}

func TestAllocateConcurrentDistinctDriversAndVehiclesAllSucceed_D05_D28(t *testing.T) {
	f := newFixture(t)
	for i := range concurrentAllocations {
		testutil.InsertDriver(t, f.pool, f.garage, fmt.Sprintf("100%02d", i))
		testutil.InsertVehicle(t, f.pool, f.garage, fmt.Sprintf("V%02d", i))
		f.insertTrip(t, fmt.Sprintf("V%03d", i), "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	}

	outcomes := allocateConcurrently(f, t, func(i int) (string, string, string) {
		return fmt.Sprintf("V%03d", i), fmt.Sprintf("100%02d", i), fmt.Sprintf("V%02d", i)
	})

	require.Equal(t, map[string]int{"ok": concurrentAllocations}, outcomes)
}

func TestAllocateTripThatAlreadyDepartedIsAllowed_D19(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-11-20T08:00:00", "2026-11-20T12:00:00")

	view, err := f.svc.AllocateTrip(t.Context(), "V001", "12345", "40512")

	require.NoError(t, err)
	require.Equal(t, "allocated", view.AllocationStatus())
}

func TestAllocateVehicleDoesNotNeedToStartWhereItArrived_D20(t *testing.T) {
	f := newFixture(t)
	testutil.InsertDriver(t, f.pool, f.garage, "12345")
	testutil.InsertDriver(t, f.pool, f.garage, "23456")
	testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	f.insertTrip(t, "V001", "2026-12-01T08:00:00", "2026-12-01T12:00:00")
	f.insertTripFrom(t, "V002", "CBA", "2026-12-01T14:00:00", "2026-12-01T22:00:00")
	require.NoError(t, f.allocateTrip(t, "V001", "12345", "40512"))

	err := f.allocateTrip(t, "V002", "23456", "40512")

	require.NoError(t, err)
}
