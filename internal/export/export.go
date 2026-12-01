package export

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

const (
	lineWidth       = 80
	headerRecord    = "1"
	detailRecord    = "2"
	footerRecord    = "9"
	dateLayout      = "20060102"
	generatedLayout = "20060102150405"
	localLayout     = "200601021504"
)

var (
	ErrOverflow  = errors.New("value is wider than the field")
	ErrNotASCII  = errors.New("value is not printable ASCII")
	ErrNotDigits = errors.New("value is not made of digits")
)

var situationCodes = map[string]string{
	"allocated": "A",
	"pending":   "P",
	"cancelled": "C",
}

type Header struct {
	GarageCode  string
	Date        time.Time
	GeneratedAt time.Time
}

type field struct {
	name    string
	value   string
	width   int
	numeric bool
}

func Build(header Header, trips []domain.TripView) ([]byte, error) {
	var file strings.Builder
	file.Grow((len(trips) + 2) * (lineWidth + 1))

	if err := writeLine(&file, headerFields(header)); err != nil {
		return nil, fmt.Errorf("header: %w", err)
	}
	var cancelled, pending int
	for i, trip := range trips {
		if err := writeLine(&file, detailFields(i+1, trip)); err != nil {
			return nil, fmt.Errorf("detail %d (%s): %w", i+1, trip.ExternalID, err)
		}
		switch trip.AllocationStatus() {
		case "cancelled":
			cancelled++
		case "pending":
			pending++
		}
	}
	if err := writeLine(&file, footerFields(len(trips), cancelled, pending)); err != nil {
		return nil, fmt.Errorf("footer: %w", err)
	}
	return []byte(file.String()), nil
}

func headerFields(header Header) []field {
	return []field{
		{"record", headerRecord, 1, true},
		{"garage", header.GarageCode, 6, false},
		{"date", header.Date.Format(dateLayout), 8, true},
		{"generated_at", header.GeneratedAt.UTC().Format(generatedLayout), 14, true},
		{"filler", "", 51, false},
	}
}

func detailFields(sequence int, trip domain.TripView) []field {
	var registration, prefix string
	if trip.Allocation != nil {
		registration, prefix = trip.Allocation.DriverRegistration, trip.Allocation.VehiclePrefix
	}
	return []field{
		{"record", detailRecord, 1, true},
		{"sequence", strconv.Itoa(sequence), 6, true},
		{"external_id", trip.ExternalID, 12, false},
		{"line_code", trip.LineCode, 6, false},
		{"origin", trip.Origin.Code, 3, false},
		{"destination", trip.Destination.Code, 3, false},
		{"departure", trip.LocalDeparture().Format(localLayout), 12, true},
		{"arrival", trip.LocalArrival().Format(localLayout), 12, true},
		{"driver_registration", registration, 8, true},
		{"vehicle_prefix", prefix, 6, false},
		{"situation", situationCodes[trip.AllocationStatus()], 1, false},
		{"filler", "", 10, false},
	}
}

func footerFields(details, cancelled, pending int) []field {
	return []field{
		{"record", footerRecord, 1, true},
		{"details", strconv.Itoa(details), 6, true},
		{"cancelled", strconv.Itoa(cancelled), 6, true},
		{"pending", strconv.Itoa(pending), 6, true},
		{"filler", "", 61, false},
	}
}

func writeLine(file *strings.Builder, fields []field) error {
	var line strings.Builder
	line.Grow(lineWidth)
	for _, f := range fields {
		format := alpha
		if f.numeric {
			format = num
		}
		formatted, err := format(f.value, f.width)
		if err != nil {
			return fmt.Errorf("field %s %q: %w", f.name, f.value, err)
		}
		line.WriteString(formatted)
	}
	if line.Len() != lineWidth {
		return fmt.Errorf("line has %d characters instead of %d", line.Len(), lineWidth)
	}
	file.WriteString(line.String())
	file.WriteByte('\n')
	return nil
}

func num(value string, width int) (string, error) {
	for _, r := range value {
		if r < '0' || r > '9' {
			return "", ErrNotDigits
		}
	}
	if len(value) > width {
		return "", ErrOverflow
	}
	return strings.Repeat("0", width-len(value)) + value, nil
}

func alpha(value string, width int) (string, error) {
	for _, r := range value {
		if r < ' ' || r > '~' {
			return "", ErrNotASCII
		}
	}
	if len(value) > width {
		return "", ErrOverflow
	}
	return value + strings.Repeat(" ", width-len(value)), nil
}
