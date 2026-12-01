package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

func references() domain.References {
	return domain.References{
		Garages: map[string]domain.Garage{
			"GAR01": {ID: 1, Code: "GAR01"},
		},
		Terminals: map[string]domain.Terminal{
			"BSB": {Code: "BSB", City: "Brasília", Location: saoPaulo},
			"GYN": {Code: "GYN", City: "Goiânia", Location: saoPaulo},
			"CBA": {Code: "CBA", City: "Cuiabá", Location: cuiaba},
			"MAO": {Code: "MAO", City: "Manaus", Location: manaus},
		},
	}
}

func validInput() domain.TripInput {
	return domain.TripInput{
		ExternalID:  "V20261201001",
		GarageCode:  "GAR01",
		LineCode:    "L1020",
		Origin:      "CBA",
		Destination: "GYN",
		Departure:   "2026-12-01T20:00:00",
		Arrival:     "2026-12-02T11:00:00",
		Status:      "scheduled",
		UpdatedAt:   "2026-11-30T14:05:00Z",
	}
}

func fields(errs []domain.FieldError) []string {
	names := make([]string, 0, len(errs))
	for _, err := range errs {
		names = append(names, err.Field)
	}
	return names
}

func TestValidateTripConvertsEachLocalTimeInItsTerminalTimezone_D02(t *testing.T) {
	trip, errs := domain.ValidateTrip(validInput(), references())

	require.Empty(t, errs)
	require.Equal(t, domain.Trip{
		ExternalID:      "V20261201001",
		GarageID:        1,
		LineCode:        "L1020",
		Origin:          "CBA",
		Destination:     "GYN",
		Departure:       time.Date(2026, 12, 1, 20, 0, 0, 0, cuiaba),
		Arrival:         time.Date(2026, 12, 2, 11, 0, 0, 0, saoPaulo),
		Status:          domain.StatusScheduled,
		SourceUpdatedAt: time.Date(2026, 11, 30, 14, 5, 0, 0, time.UTC),
	}, trip)
	require.Equal(t, "2026-12-02T00:00:00Z", trip.Departure.UTC().Format(time.RFC3339))
	require.Equal(t, "2026-12-02T14:00:00Z", trip.Arrival.UTC().Format(time.RFC3339))
	require.Equal(t, 14*time.Hour, trip.Arrival.Sub(trip.Departure))
}

func TestValidateTripComparesInstantsInsteadOfLocalClocks_D04(t *testing.T) {
	cases := []struct {
		name    string
		arrival string
		valid   bool
	}{
		{"BSB 10:00 to MAO 09:30 lasts 30 minutes", "2026-12-01T09:30:00", true},
		{"BSB 10:00 to MAO 08:30 arrives before departing", "2026-12-01T08:30:00", false},
		{"BSB 10:00 to MAO 09:00 arrives at the departure instant", "2026-12-01T09:00:00", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := validInput()
			input.Origin, input.Destination = "BSB", "MAO"
			input.Departure, input.Arrival = "2026-12-01T10:00:00", c.arrival

			_, errs := domain.ValidateTrip(input, references())

			if c.valid {
				require.Empty(t, errs)
				return
			}
			require.Equal(t, []string{"arrival"}, fields(errs))
		})
	}
}

func TestValidateTripRejectsEachInvalidField(t *testing.T) {
	cases := []struct {
		name   string
		change func(*domain.TripInput)
		field  string
	}{
		{"missing external_id", func(i *domain.TripInput) { i.ExternalID = "" }, "external_id"},
		{"external_id with 13 characters", func(i *domain.TripInput) { i.ExternalID = "V202612010011" }, "external_id"},
		{"external_id with a space", func(i *domain.TripInput) { i.ExternalID = "V2026 001" }, "external_id"},
		{"non-ASCII external_id", func(i *domain.TripInput) { i.ExternalID = "TRIPÇ" }, "external_id"},
		{"unknown garage", func(i *domain.TripInput) { i.GarageCode = "GAR99" }, "garage_code"},
		{"missing line_code", func(i *domain.TripInput) { i.LineCode = "" }, "line_code"},
		{"line_code with 7 characters", func(i *domain.TripInput) { i.LineCode = "L102030" }, "line_code"},
		{"lowercase line_code", func(i *domain.TripInput) { i.LineCode = "l1020" }, "line_code"},
		{"unknown origin", func(i *domain.TripInput) { i.Origin = "XYZ" }, "origin"},
		{"unknown destination", func(i *domain.TripInput) { i.Destination = "XYZ" }, "destination"},
		{"origin equals destination", func(i *domain.TripInput) { i.Destination = "CBA"; i.Arrival = "2026-12-02T11:00:00" }, "destination"},
		{"departure with offset", func(i *domain.TripInput) { i.Departure = "2026-12-01T20:00:00-04:00" }, "departure"},
		{"departure in another format", func(i *domain.TripInput) { i.Departure = "01/12/2026 20:00" }, "departure"},
		{"arrival with Z", func(i *domain.TripInput) { i.Arrival = "2026-12-02T14:00:00Z" }, "arrival"},
		{"invalid status", func(i *domain.TripInput) { i.Status = "done" }, "status"},
		{"updated_at without offset", func(i *domain.TripInput) { i.UpdatedAt = "2026-11-30T14:05:00" }, "updated_at"},
		{"missing updated_at", func(i *domain.TripInput) { i.UpdatedAt = "" }, "updated_at"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input := validInput()
			c.change(&input)

			trip, errs := domain.ValidateTrip(input, references())

			require.Equal(t, []string{c.field}, fields(errs))
			require.NotEmpty(t, errs[0].Message)
			require.Zero(t, trip)
		})
	}
}

func TestValidateTripNamesTheMissingTerminal(t *testing.T) {
	input := validInput()
	input.Origin = "XYZ"

	_, errs := domain.ValidateTrip(input, references())

	require.Equal(t, []domain.FieldError{{Field: "origin", Message: "terminal XYZ não existe"}}, errs)
}

func TestValidateTripReturnsEveryErrorOfTheItemTogether(t *testing.T) {
	input := domain.TripInput{
		ExternalID:  strings.Repeat("V", 13),
		GarageCode:  "GAR99",
		LineCode:    "L1020",
		Origin:      "XYZ",
		Destination: "GYN",
		Departure:   "2026-12-01T20:00:00Z",
		Arrival:     "2026-12-02T11:00:00",
		Status:      "done",
		UpdatedAt:   "yesterday",
	}

	_, errs := domain.ValidateTrip(input, references())

	require.Equal(t, []string{"external_id", "garage_code", "origin", "departure", "status", "updated_at"}, fields(errs))
}

func TestValidateTripTruncatesUpdatedAtToDatabasePrecision_D24(t *testing.T) {
	input := validInput()
	input.UpdatedAt = "2026-11-30T11:05:00.1234567-03:00"

	trip, errs := domain.ValidateTrip(input, references())

	require.Empty(t, errs)
	require.Equal(t, time.Date(2026, 11, 30, 14, 5, 0, 123456000, time.UTC), trip.SourceUpdatedAt)
}
