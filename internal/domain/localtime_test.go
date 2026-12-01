package domain_test

import (
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/stretchr/testify/require"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

func mustLoadLocation(name string) *time.Location {
	location, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return location
}

var (
	saoPaulo = mustLoadLocation("America/Sao_Paulo")
	cuiaba   = mustLoadLocation("America/Cuiaba")
	manaus   = mustLoadLocation("America/Manaus")
)

func TestParseLocalReadsTheWallClockInTheGivenTimezone(t *testing.T) {
	parsed, err := domain.ParseLocal("2026-12-01T20:00:00", cuiaba)

	require.NoError(t, err)
	require.Equal(t, "2026-12-02T00:00:00Z", parsed.UTC().Format(time.RFC3339))
	require.Equal(t, "2026-12-01T20:00:00-04:00", parsed.Format(time.RFC3339))
	require.Equal(t, cuiaba, parsed.Location())
}

func TestParseLocalRejectsOffset_D03(t *testing.T) {
	for _, value := range []string{
		"2026-12-01T20:00:00-04:00",
		"2026-12-01T20:00:00+00:00",
		"2026-12-01T20:00:00Z",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := domain.ParseLocal(value, cuiaba)

			require.ErrorIs(t, err, domain.ErrLocalTimeHasOffset)
		})
	}
}

func TestParseLocalRejectsAnyOtherFormat(t *testing.T) {
	for _, value := range []string{
		"",
		"tomorrow",
		"2026-12-01",
		"2026-12-01 20:00:00",
		"2026-12-01T20:00",
		"2026-12-01T20:00:00.000",
		"2026-02-30T10:00:00",
		"2026-12-01T24:00:00",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := domain.ParseLocal(value, cuiaba)

			require.ErrorIs(t, err, domain.ErrLocalTimeFormat)
		})
	}
}

func TestParseLocalAcceptsWallClockSkippedByDaylightSaving_D03(t *testing.T) {
	parsed, err := domain.ParseLocal("2018-11-04T00:30:00", saoPaulo)

	require.NoError(t, err)
	require.Contains(t, []string{"2018-11-04T02:30:00Z", "2018-11-04T03:30:00Z"}, parsed.UTC().Format(time.RFC3339))
}
