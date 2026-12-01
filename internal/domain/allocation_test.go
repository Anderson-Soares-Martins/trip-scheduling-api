package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

func TestValidateAllocationRequestAcceptsRegistrationAndPrefixFormats(t *testing.T) {
	for _, c := range []struct{ registration, prefix string }{
		{"12345", "40512"},
		{"1", "A"},
		{"12345678", "ABC123"},
	} {
		require.NoError(t, domain.ValidateAllocationRequest(c.registration, c.prefix))
	}
}

func TestValidateAllocationRequestRejectsInvalidFormatsAsInvalidBody(t *testing.T) {
	cases := []struct {
		name         string
		registration string
		prefix       string
		details      map[string]string
	}{
		{"empty registration", "", "40512", map[string]string{"driver_registration": "obrigatória, com 1 a 8 dígitos"}},
		{"registration with 9 digits", "123456789", "40512", map[string]string{"driver_registration": "obrigatória, com 1 a 8 dígitos"}},
		{"registration with letters", "12A45", "40512", map[string]string{"driver_registration": "obrigatória, com 1 a 8 dígitos"}},
		{"lowercase prefix", "12345", "abc", map[string]string{"vehicle_prefix": "obrigatório, com 1 a 6 caracteres entre A-Z e 0-9"}},
		{"prefix with 7 characters", "12345", "ABC1234", map[string]string{"vehicle_prefix": "obrigatório, com 1 a 6 caracteres entre A-Z e 0-9"}},
		{"both invalid", "", "", map[string]string{
			"driver_registration": "obrigatória, com 1 a 8 dígitos",
			"vehicle_prefix":      "obrigatório, com 1 a 6 caracteres entre A-Z e 0-9",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := domain.ValidateAllocationRequest(c.registration, c.prefix)

			var domainErr *domain.Error
			require.True(t, errors.As(err, &domainErr))
			require.Equal(t, domain.KindInvalid, domainErr.Kind)
			require.Equal(t, "invalid_body", domainErr.Code)
			require.Equal(t, c.details, domainErr.Details)
		})
	}
}

func TestAllocationStatusFollowsStatusThenAllocation(t *testing.T) {
	allocation := &domain.AllocationView{DriverRegistration: "12345", DriverName: "João Silva", VehiclePrefix: "40512"}

	require.Equal(t, "pending", domain.TripView{Status: domain.StatusScheduled}.AllocationStatus())
	require.Equal(t, "allocated", domain.TripView{Status: domain.StatusScheduled, Allocation: allocation}.AllocationStatus())
	require.Equal(t, "cancelled", domain.TripView{Status: domain.StatusCancelled}.AllocationStatus())
}

func TestTripViewShowsEachTimeInItsTerminalTimezone_D15(t *testing.T) {
	view := domain.TripView{
		Origin:      domain.Terminal{Code: "CBA", Location: cuiaba},
		Destination: domain.Terminal{Code: "GYN", Location: saoPaulo},
		Departure:   time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		Arrival:     time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC),
	}

	require.Equal(t, "2026-12-01T20:00:00-04:00", view.LocalDeparture().Format(time.RFC3339))
	require.Equal(t, "2026-12-02T11:00:00-03:00", view.LocalArrival().Format(time.RFC3339))
}
