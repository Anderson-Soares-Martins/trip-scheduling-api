package export

import (
	"strings"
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

	cba = domain.Terminal{Code: "CBA", City: "Cuiabá", Location: cuiaba}
	gyn = domain.Terminal{Code: "GYN", City: "Goiânia", Location: saoPaulo}

	header = Header{
		GarageCode:  "GAR01",
		Date:        time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		GeneratedAt: time.Date(2026, 12, 1, 12, 30, 45, 0, saoPaulo),
	}
)

const exampleLine = "2000001V20261201001L1020 CBAGYN2026120120002026120211000001234540512 A          "

func exampleTrip() domain.TripView {
	return domain.TripView{
		ExternalID:  "V20261201001",
		LineCode:    "L1020",
		Origin:      cba,
		Destination: gyn,
		Departure:   time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		Arrival:     time.Date(2026, 12, 2, 14, 0, 0, 0, time.UTC),
		Status:      domain.StatusScheduled,
		Allocation:  &domain.AllocationView{DriverRegistration: "12345", DriverName: "João Silva", VehiclePrefix: "40512"},
	}
}

func pendingTrip(externalID string) domain.TripView {
	trip := exampleTrip()
	trip.ExternalID = externalID
	trip.Allocation = nil
	return trip
}

func cancelledTrip(externalID string) domain.TripView {
	trip := pendingTrip(externalID)
	trip.Status = domain.StatusCancelled
	return trip
}

func lines(t *testing.T, file []byte) []string {
	t.Helper()
	content := string(file)
	require.True(t, strings.HasSuffix(content, "\n"), "file must end with a line break")
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

func TestBuildReproducesTheChallengeExampleLineByteByByte(t *testing.T) {
	file, err := Build(header, []domain.TripView{exampleTrip()})

	require.NoError(t, err)
	require.Len(t, exampleLine, lineWidth)
	require.Equal(t, exampleLine, lines(t, file)[1])
}

func TestBuildWritesHeaderDetailsAndFooterWithCounts_D16(t *testing.T) {
	trips := []domain.TripView{pendingTrip("V001"), cancelledTrip("V002"), exampleTrip(), pendingTrip("V004")}

	file, err := Build(header, trips)

	require.NoError(t, err)
	got := lines(t, file)
	require.Len(t, got, 6)
	require.Equal(t, "1GAR01 2026120120261201153045"+strings.Repeat(" ", 51), got[0])
	require.Equal(t, "2000001V001", got[1][:11])
	require.Equal(t, "2000002V002", got[2][:11])
	require.Equal(t, "2000003V20261201001", got[3][:19])
	require.Equal(t, "2000004V004", got[4][:11])
	require.Equal(t, "9000004000001000002"+strings.Repeat(" ", 61), got[5])
	for i, line := range got {
		require.Len(t, line, lineWidth, "line %d", i+1)
	}
	require.Equal(t, 6*(lineWidth+1), len(file))
}

func TestBuildShowsEachSituationWithoutAllocationAsZerosAndBlanks(t *testing.T) {
	file, err := Build(header, []domain.TripView{exampleTrip(), pendingTrip("V002"), cancelledTrip("V003")})

	require.NoError(t, err)
	got := lines(t, file)
	require.Equal(t, "0001234540512 A", got[1][55:70])
	require.Equal(t, "00000000      P", got[2][55:70])
	require.Equal(t, "00000000      C", got[3][55:70])
}

func TestBuildOfADayWithoutTripsHasOnlyHeaderAndFooter_D16(t *testing.T) {
	file, err := Build(header, nil)

	require.NoError(t, err)
	got := lines(t, file)
	require.Len(t, got, 2)
	require.Equal(t, "1GAR01 ", got[0][:7])
	require.Equal(t, "9000000000000000000"+strings.Repeat(" ", 61), got[1])
}

func TestBuildRejectsValuesThatDoNotFitInsteadOfTruncating_D17(t *testing.T) {
	cases := []struct {
		name   string
		header Header
		trip   func(*domain.TripView)
		want   error
	}{
		{"external_id longer than 12", header, func(v *domain.TripView) { v.ExternalID = "V202612010011" }, ErrOverflow},
		{"non-ASCII external_id", header, func(v *domain.TripView) { v.ExternalID = "TRIPÇ" }, ErrNotASCII},
		{"line code longer than 6", header, func(v *domain.TripView) { v.LineCode = "L102030" }, ErrOverflow},
		{"registration longer than 8", header, func(v *domain.TripView) { v.Allocation.DriverRegistration = "123456789" }, ErrOverflow},
		{"registration with letters", header, func(v *domain.TripView) { v.Allocation.DriverRegistration = "12A45" }, ErrNotDigits},
		{"garage code longer than 6", Header{GarageCode: "GARAGE1", Date: header.Date, GeneratedAt: header.GeneratedAt}, func(*domain.TripView) {}, ErrOverflow},
		{"departure before year 0", header, func(v *domain.TripView) { v.Departure = time.Date(-1, 1, 1, 0, 0, 0, 0, time.UTC) }, ErrNotDigits},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			trip := exampleTrip()
			c.trip(&trip)

			file, err := Build(c.header, []domain.TripView{trip})

			require.ErrorIs(t, err, c.want)
			require.Nil(t, file)
		})
	}
}

func TestNumPadsWithZerosOnTheLeft(t *testing.T) {
	for _, c := range []struct {
		value string
		width int
		want  string
	}{
		{"12345", 8, "00012345"},
		{"", 6, "000000"},
		{"123456", 6, "123456"},
	} {
		got, err := num(c.value, c.width)

		require.NoError(t, err)
		require.Equal(t, c.want, got)
	}
}

func TestAlphaPadsWithSpacesOnTheRight(t *testing.T) {
	for _, c := range []struct {
		value string
		width int
		want  string
	}{
		{"L1020", 6, "L1020 "},
		{"", 3, "   "},
		{"V20261201001", 12, "V20261201001"},
	} {
		got, err := alpha(c.value, c.width)

		require.NoError(t, err)
		require.Equal(t, c.want, got)
	}
}

func TestNumAndAlphaRejectInvalidValues_D17(t *testing.T) {
	_, err := num("1234567", 6)
	require.ErrorIs(t, err, ErrOverflow)
	_, err = num("-12", 6)
	require.ErrorIs(t, err, ErrNotDigits)
	_, err = alpha("ABCDEFG", 6)
	require.ErrorIs(t, err, ErrOverflow)
	_, err = alpha("São", 6)
	require.ErrorIs(t, err, ErrNotASCII)
	_, err = alpha("A\nB", 6)
	require.ErrorIs(t, err, ErrNotASCII)
}
