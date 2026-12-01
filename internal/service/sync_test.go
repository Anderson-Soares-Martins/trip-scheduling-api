package service_test

import (
	"fmt"
	"os"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/clock"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/service"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/store"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/testutil"
)

func TestMain(m *testing.M) {
	os.Exit(testutil.Main(m))
}

var (
	now           = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)
	firstVersion  = time.Date(2026, 11, 30, 14, 5, 0, 0, time.UTC)
	secondVersion = time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC)
)

type fixture struct {
	svc    *service.Service
	pool   *pgxpool.Pool
	garage testutil.Garage
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := testutil.DB(t)
	return fixture{
		svc:    service.New(store.New(pool), clock.Fixed{T: now}, 8*time.Hour),
		pool:   pool,
		garage: testutil.InsertGarage(t, pool, "GAR01"),
	}
}

func (f fixture) sync(t *testing.T, inputs ...domain.TripInput) service.SyncReport {
	t.Helper()
	report, err := f.svc.SyncTrips(t.Context(), inputs)
	require.NoError(t, err)
	return report
}

func (f fixture) allocate(t *testing.T, externalID string) {
	t.Helper()
	driver := testutil.InsertDriver(t, f.pool, f.garage, "12345")
	vehicle := testutil.InsertVehicle(t, f.pool, f.garage, "40512")
	testutil.AllocateTrip(t, f.pool, externalID, driver, vehicle)
}

func tripInput(externalID string) domain.TripInput {
	return domain.TripInput{
		ExternalID:  externalID,
		GarageCode:  "GAR01",
		LineCode:    "L1020",
		Origin:      "CBA",
		Destination: "GYN",
		Departure:   "2026-12-01T20:00:00",
		Arrival:     "2026-12-02T11:00:00",
		Status:      "scheduled",
		UpdatedAt:   firstVersion.Format(time.RFC3339),
	}
}

func newerVersion(input domain.TripInput, change func(*domain.TripInput)) domain.TripInput {
	input.UpdatedAt = secondVersion.Format(time.RFC3339)
	change(&input)
	return input
}

func outcomes(report service.SyncReport) []string {
	labels := make([]string, 0, len(report.Results))
	for _, result := range report.Results {
		label := string(result.Outcome)
		if result.Reason != "" {
			label += ":" + string(result.Reason)
		}
		if result.AllocationRemoved {
			label += "+allocation_removed"
		}
		labels = append(labels, label)
	}
	return labels
}

func requireUnallocated(t *testing.T, row testutil.TripRow) {
	t.Helper()
	require.Nil(t, row.DriverID)
	require.Nil(t, row.VehicleID)
	require.Nil(t, row.RestUntil)
	require.Nil(t, row.AllocatedAt)
}

func TestSyncCreatesTripStoringInstantAndLocalClock_D02(t *testing.T) {
	f := newFixture(t)

	report := f.sync(t, tripInput("V001"))

	require.Equal(t, service.SyncReport{
		Summary: service.SyncSummary{Received: 1, Created: 1},
		Results: []service.SyncItemResult{{Index: 0, ExternalID: "V001", Outcome: service.OutcomeCreated}},
	}, report)
	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, testutil.TripRow{
		ExternalID:      "V001",
		GarageID:        f.garage.ID,
		LineCode:        "L1020",
		Origin:          "CBA",
		Destination:     "GYN",
		DepartureAt:     time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		ArrivalAt:       time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC),
		DepartureLocal:  "2026-12-01 20:00:00",
		ArrivalLocal:    "2026-12-02 11:00:00",
		Status:          "scheduled",
		SourceUpdatedAt: firstVersion,
	}, row)
}

func TestSyncCreatesCancelledTripWithCancellationTime(t *testing.T) {
	f := newFixture(t)
	input := tripInput("V001")
	input.Status = "cancelled"

	f.sync(t, input)

	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, "cancelled", row.Status)
	require.Equal(t, &now, row.CancelledAt)
}

func TestSyncResentBatchIsIgnoredAndLeavesDatabaseIdentical_D09(t *testing.T) {
	f := newFixture(t)
	batch := []domain.TripInput{tripInput("V001"), tripInput("V002"), tripInput("V003")}

	first := f.sync(t, batch...)
	dumpAfterFirst := testutil.DumpTrips(t, f.pool)
	second := f.sync(t, batch...)
	third := f.sync(t, batch...)

	require.Equal(t, []string{"created", "created", "created"}, outcomes(first))
	for _, report := range []service.SyncReport{second, third} {
		require.Equal(t, []string{"ignored:same_version", "ignored:same_version", "ignored:same_version"}, outcomes(report))
		require.Equal(t, service.SyncSummary{Received: 3, Ignored: 3}, report.Summary)
	}
	require.Equal(t, dumpAfterFirst, testutil.DumpTrips(t, f.pool))
	require.Equal(t, 3, testutil.CountTrips(t, f.pool))
}

func TestSyncSameVersionWithDifferentContentIsIgnored_D09(t *testing.T) {
	f := newFixture(t)
	f.sync(t, tripInput("V001"))
	sameVersion := tripInput("V001")
	sameVersion.LineCode = "L9999"

	report := f.sync(t, sameVersion)

	require.Equal(t, []string{"ignored:same_version"}, outcomes(report))
	require.Equal(t, "L1020", testutil.LoadTrip(t, f.pool, "V001").LineCode)
}

func TestSyncOlderVersionIsIgnoredAsStale_D09(t *testing.T) {
	f := newFixture(t)
	newer := newerVersion(tripInput("V001"), func(i *domain.TripInput) { i.LineCode = "L2000" })
	f.sync(t, newer)
	dumpBefore := testutil.DumpTrips(t, f.pool)

	report := f.sync(t, tripInput("V001"))

	require.Equal(t, []string{"ignored:stale"}, outcomes(report))
	require.Equal(t, dumpBefore, testutil.DumpTrips(t, f.pool))
}

func TestSyncNewerVersionUpdatesEveryField(t *testing.T) {
	f := newFixture(t)
	other := testutil.InsertGarage(t, f.pool, "GAR02")
	f.sync(t, tripInput("V001"))
	newer := newerVersion(tripInput("V001"), func(i *domain.TripInput) {
		i.GarageCode = "GAR02"
		i.LineCode = "L2000"
		i.Origin, i.Destination = "BSB", "MAO"
		i.Departure, i.Arrival = "2026-12-01T10:00:00", "2026-12-01T09:30:00"
	})

	report := f.sync(t, newer)

	require.Equal(t, []string{"updated"}, outcomes(report))
	require.Equal(t, service.SyncSummary{Received: 1, Updated: 1}, report.Summary)
	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, other.ID, row.GarageID)
	require.Equal(t, "L2000", row.LineCode)
	require.Equal(t, []string{"BSB", "MAO"}, []string{row.Origin, row.Destination})
	require.Equal(t, time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC), row.DepartureAt)
	require.Equal(t, time.Date(2026, 12, 1, 13, 30, 0, 0, time.UTC), row.ArrivalAt)
	require.Equal(t, []string{"2026-12-01 10:00:00", "2026-12-01 09:30:00"}, []string{row.DepartureLocal, row.ArrivalLocal})
	require.Equal(t, secondVersion, row.SourceUpdatedAt)
}

func TestSyncUpdatedAtBelowMicrosecondStaysIdempotent_D24(t *testing.T) {
	f := newFixture(t)
	input := tripInput("V001")
	input.UpdatedAt = "2026-11-30T14:05:00.1234567Z"

	first := f.sync(t, input)
	second := f.sync(t, input)

	require.Equal(t, []string{"created"}, outcomes(first))
	require.Equal(t, []string{"ignored:same_version"}, outcomes(second))
	require.Equal(t, time.Date(2026, 11, 30, 14, 5, 0, 123456000, time.UTC), testutil.LoadTrip(t, f.pool, "V001").SourceUpdatedAt)
}

func TestSyncStoresValidItemsAndReportsTheInvalidOne_D10(t *testing.T) {
	f := newFixture(t)
	invalid := tripInput("V009")
	invalid.Origin = "XYZ"

	report := f.sync(t, tripInput("V001"), tripInput("V002"), invalid, tripInput("V003"))

	require.Equal(t, service.SyncSummary{Received: 4, Created: 3, Failed: 1}, report.Summary)
	require.Equal(t, service.SyncItemResult{
		Index:      2,
		ExternalID: "V009",
		Outcome:    service.OutcomeFailed,
		Errors:     []domain.FieldError{{Field: "origin", Message: "terminal XYZ não existe"}},
	}, report.Results[2])
	require.Equal(t, 3, testutil.CountTrips(t, f.pool))
}

func TestSyncReportsEveryErrorOfAnItem(t *testing.T) {
	f := newFixture(t)
	input := tripInput("V001")
	input.GarageCode = "GAR99"
	input.Destination = "CBA"
	input.Status = "done"

	report := f.sync(t, input)

	fields := []string{}
	for _, err := range report.Results[0].Errors {
		fields = append(fields, err.Field)
	}
	require.Equal(t, []string{"garage_code", "destination", "status"}, fields)
	require.Zero(t, testutil.CountTrips(t, f.pool))
}

func TestSyncRejectsInvalidItems(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.TripInput)
		field  string
	}{
		{"unknown terminal", func(i *domain.TripInput) { i.Destination = "XYZ" }, "destination"},
		{"unknown garage", func(i *domain.TripInput) { i.GarageCode = "GAR99" }, "garage_code"},
		{"origin equals destination", func(i *domain.TripInput) { i.Destination = "CBA" }, "destination"},
		{"invalid status", func(i *domain.TripInput) { i.Status = "done" }, "status"},
		{"departure with offset", func(i *domain.TripInput) { i.Departure = "2026-12-01T20:00:00-04:00" }, "departure"},
		{"external_id with 13 characters", func(i *domain.TripInput) { i.ExternalID = "V202612010011" }, "external_id"},
		{"line_code with 7 characters", func(i *domain.TripInput) { i.LineCode = "L102030" }, "line_code"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			input := tripInput("V001")
			c.change(&input)

			report := f.sync(t, input)

			require.Equal(t, []string{"failed"}, outcomes(report))
			require.Len(t, report.Results[0].Errors, 1)
			require.Equal(t, c.field, report.Results[0].Errors[0].Field)
			require.Zero(t, testutil.CountTrips(t, f.pool))
		})
	}
}

func TestSyncRepeatedExternalIDInBatchKeepsNewestVersionInAnyOrder_D21(t *testing.T) {
	older := tripInput("V001")
	newer := newerVersion(tripInput("V001"), func(i *domain.TripInput) { i.LineCode = "L2000" })
	cases := []struct {
		name     string
		batch    []domain.TripInput
		outcomes []string
	}{
		{"older first", []domain.TripInput{older, newer}, []string{"created", "updated"}},
		{"newer first", []domain.TripInput{newer, older}, []string{"created", "ignored:stale"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)

			report := f.sync(t, c.batch...)

			require.Equal(t, c.outcomes, outcomes(report))
			row := testutil.LoadTrip(t, f.pool, "V001")
			require.Equal(t, "L2000", row.LineCode)
			require.Equal(t, secondVersion, row.SourceUpdatedAt)
			require.Equal(t, 1, testutil.CountTrips(t, f.pool))
		})
	}
}

func TestSyncCancelledVersionReleasesAllocation_D12(t *testing.T) {
	f := newFixture(t)
	f.sync(t, tripInput("V001"))
	f.allocate(t, "V001")

	report := f.sync(t, newerVersion(tripInput("V001"), func(i *domain.TripInput) { i.Status = "cancelled" }))

	require.Equal(t, []string{"updated+allocation_removed"}, outcomes(report))
	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, "cancelled", row.Status)
	require.Equal(t, &now, row.CancelledAt)
	requireUnallocated(t, row)
}

func TestSyncScheduleChangeRemovesAllocation_D11(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.TripInput)
	}{
		{"departure", func(i *domain.TripInput) { i.Departure = "2026-12-01T19:00:00" }},
		{"arrival", func(i *domain.TripInput) { i.Arrival = "2026-12-02T12:00:00" }},
		{"origin", func(i *domain.TripInput) { i.Origin = "BSB" }},
		{"destination", func(i *domain.TripInput) { i.Destination = "BSB" }},
		{"garage", func(i *domain.TripInput) { i.GarageCode = "GAR02" }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			testutil.InsertGarage(t, f.pool, "GAR02")
			f.sync(t, tripInput("V001"))
			f.allocate(t, "V001")

			report := f.sync(t, newerVersion(tripInput("V001"), c.change))

			require.Equal(t, []string{"updated+allocation_removed"}, outcomes(report))
			row := testutil.LoadTrip(t, f.pool, "V001")
			require.Equal(t, "scheduled", row.Status)
			requireUnallocated(t, row)
		})
	}
}

func TestSyncLineCodeChangeKeepsAllocation_D11(t *testing.T) {
	f := newFixture(t)
	f.sync(t, tripInput("V001"))
	f.allocate(t, "V001")
	allocated := testutil.LoadTrip(t, f.pool, "V001")

	report := f.sync(t, newerVersion(tripInput("V001"), func(i *domain.TripInput) { i.LineCode = "L2000" }))

	require.Equal(t, []string{"updated"}, outcomes(report))
	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, "L2000", row.LineCode)
	require.Equal(t, allocated.DriverID, row.DriverID)
	require.Equal(t, allocated.VehicleID, row.VehicleID)
	require.Equal(t, allocated.RestUntil, row.RestUntil)
	require.Equal(t, allocated.AllocatedAt, row.AllocatedAt)
}

func TestSyncScheduleChangeOfUnallocatedTripRemovesNothing_D11(t *testing.T) {
	f := newFixture(t)
	f.sync(t, tripInput("V001"))

	report := f.sync(t, newerVersion(tripInput("V001"), func(i *domain.TripInput) { i.Departure = "2026-12-01T19:00:00" }))

	require.Equal(t, []string{"updated"}, outcomes(report))
}

func TestSyncNewerScheduledVersionReactivatesLocallyCancelledTripAsPending_D12_D13(t *testing.T) {
	f := newFixture(t)
	f.sync(t, tripInput("V001"))
	f.allocate(t, "V001")
	f.cancelAt(t, "V001", now.Add(-time.Hour))

	report := f.sync(t, newerVersion(tripInput("V001"), func(*domain.TripInput) {}))

	require.Equal(t, []string{"updated"}, outcomes(report))
	row := testutil.LoadTrip(t, f.pool, "V001")
	require.Equal(t, "scheduled", row.Status)
	require.Nil(t, row.CancelledAt)
	requireUnallocated(t, row)
}

func TestSyncNewerCancelledVersionKeepsFirstCancellationTime_D12(t *testing.T) {
	f := newFixture(t)
	cancelledAt := now.Add(-time.Hour)
	f.sync(t, tripInput("V001"))
	f.cancelAt(t, "V001", cancelledAt)

	report := f.sync(t, newerVersion(tripInput("V001"), func(i *domain.TripInput) { i.Status = "cancelled" }))

	require.Equal(t, []string{"updated"}, outcomes(report))
	require.Equal(t, &cancelledAt, testutil.LoadTrip(t, f.pool, "V001").CancelledAt)
}

func TestSyncConcurrentBatchesWithSameExternalIDKeepNewestVersion(t *testing.T) {
	f := newFixture(t)
	const attempts = 20

	for attempt := range attempts {
		externalID := fmt.Sprintf("VC%03d", attempt)
		older := tripInput(externalID)
		newer := newerVersion(tripInput(externalID), func(i *domain.TripInput) { i.LineCode = "L2000" })
		start := make(chan struct{})
		errs := make(chan error, 2)
		var wg sync.WaitGroup
		for _, input := range []domain.TripInput{older, newer} {
			wg.Go(func() {
				<-start
				_, err := f.svc.SyncTrips(t.Context(), []domain.TripInput{input})
				errs <- err
			})
		}

		close(start)
		wg.Wait()
		close(errs)

		for err := range errs {
			require.NoError(t, err)
		}
		row := testutil.LoadTrip(t, f.pool, externalID)
		require.Equal(t, "L2000", row.LineCode)
		require.Equal(t, secondVersion, row.SourceUpdatedAt)
	}
	require.Equal(t, attempts, testutil.CountTrips(t, f.pool))
}
