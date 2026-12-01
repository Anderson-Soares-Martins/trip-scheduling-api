package domain

import "time"

const (
	maxRegistrationLength = 8
	maxPrefixLength       = 6
)

type Driver struct {
	ID           int64
	Registration string
	Name         string
	GarageID     int64
}

type Vehicle struct {
	ID       int64
	Prefix   string
	GarageID int64
}

type AllocationView struct {
	DriverRegistration string
	DriverName         string
	VehiclePrefix      string
}

type TripView struct {
	ExternalID  string
	LineCode    string
	Origin      Terminal
	Destination Terminal
	Departure   time.Time
	Arrival     time.Time
	Status      Status
	Allocation  *AllocationView
}

func (v TripView) AllocationStatus() string {
	switch {
	case v.Status == StatusCancelled:
		return "cancelled"
	case v.Allocation != nil:
		return "allocated"
	default:
		return "pending"
	}
}

func ValidateAllocationRequest(registration, prefix string) error {
	details := map[string]string{}
	if !isDigits(registration, maxRegistrationLength) {
		details["driver_registration"] = "obrigatória, com 1 a 8 dígitos"
	}
	if !isUppercaseAlphanumeric(prefix, maxPrefixLength) {
		details["vehicle_prefix"] = "obrigatório, com 1 a 6 caracteres entre A-Z e 0-9"
	}
	if len(details) > 0 {
		return &Error{Kind: KindInvalid, Code: "invalid_body", Message: "matrícula ou prefixo em formato inválido", Details: details}
	}
	return nil
}

func isDigits(value string, maxLength int) bool {
	if value == "" || len(value) > maxLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return true
}

func (v TripView) LocalDeparture() time.Time {
	return v.Departure.In(v.Origin.Location)
}

func (v TripView) LocalArrival() time.Time {
	return v.Arrival.In(v.Destination.Location)
}
