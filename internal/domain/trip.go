package domain

import (
	"errors"
	"fmt"
	"time"
)

type Status string

const (
	StatusScheduled Status = "scheduled"
	StatusCancelled Status = "cancelled"
)

type Garage struct {
	ID   int64
	Code string
}

type Terminal struct {
	Code     string
	City     string
	Location *time.Location
}

type References struct {
	Garages   map[string]Garage
	Terminals map[string]Terminal
}

type TripInput struct {
	ExternalID  string
	GarageCode  string
	LineCode    string
	Origin      string
	Destination string
	Departure   string
	Arrival     string
	Status      string
	UpdatedAt   string
}

type Trip struct {
	ExternalID      string
	GarageID        int64
	LineCode        string
	Origin          string
	Destination     string
	Departure       time.Time
	Arrival         time.Time
	Status          Status
	SourceUpdatedAt time.Time
}

type FieldError struct {
	Field   string
	Message string
}

const (
	maxExternalIDLength = 12
	maxLineCodeLength   = 6
	maxGarageCodeLength = 6
	databasePrecision   = time.Microsecond
)

func ValidateTrip(input TripInput, refs References) (Trip, []FieldError) {
	v := tripValidator{refs: refs}

	v.checkExternalID(input.ExternalID)
	garage := v.garage(input.GarageCode)
	v.checkLineCode(input.LineCode)
	origin, originFound := v.terminal("origin", input.Origin)
	destination, destinationFound := v.terminal("destination", input.Destination)
	if originFound && destinationFound && origin.Code == destination.Code {
		v.reject("destination", "destino deve ser diferente da origem")
	}
	departure, departureKnown := v.localTime("departure", input.Departure, origin.Location)
	arrival, arrivalKnown := v.localTime("arrival", input.Arrival, destination.Location)
	if departureKnown && arrivalKnown && !arrival.After(departure) {
		v.reject("arrival", "chegada deve ser depois da partida, comparando os instantes nos fusos de cada terminal")
	}
	status := v.status(input.Status)
	updatedAt := v.updatedAt(input.UpdatedAt)

	if len(v.errs) > 0 {
		return Trip{}, v.errs
	}
	return Trip{
		ExternalID:      input.ExternalID,
		GarageID:        garage.ID,
		LineCode:        input.LineCode,
		Origin:          origin.Code,
		Destination:     destination.Code,
		Departure:       departure,
		Arrival:         arrival,
		Status:          status,
		SourceUpdatedAt: updatedAt,
	}, nil
}

type tripValidator struct {
	refs References
	errs []FieldError
}

func (v *tripValidator) reject(field, message string) {
	v.errs = append(v.errs, FieldError{Field: field, Message: message})
}

func IsWellFormedExternalID(value string) bool {
	return isPrintableASCIIWithoutSpaces(value, maxExternalIDLength)
}

func IsWellFormedGarageCode(value string) bool {
	return isUppercaseAlphanumeric(value, maxGarageCodeLength)
}

func (v *tripValidator) checkExternalID(value string) {
	if !IsWellFormedExternalID(value) {
		v.reject("external_id", "obrigatório, com 1 a 12 caracteres ASCII imprimíveis e sem espaços")
	}
}

func (v *tripValidator) garage(code string) Garage {
	if code == "" {
		v.reject("garage_code", "obrigatório")
		return Garage{}
	}
	garage, found := v.refs.Garages[code]
	if !found {
		v.reject("garage_code", fmt.Sprintf("garagem %s não existe", code))
	}
	return garage
}

func (v *tripValidator) checkLineCode(value string) {
	if !isUppercaseAlphanumeric(value, maxLineCodeLength) {
		v.reject("line_code", "obrigatório, com 1 a 6 caracteres entre A-Z e 0-9")
	}
}

func (v *tripValidator) terminal(field, code string) (Terminal, bool) {
	if code == "" {
		v.reject(field, "obrigatório")
		return Terminal{}, false
	}
	terminal, found := v.refs.Terminals[code]
	if !found {
		v.reject(field, fmt.Sprintf("terminal %s não existe", code))
	}
	return terminal, found
}

func (v *tripValidator) localTime(field, value string, location *time.Location) (time.Time, bool) {
	locationKnown := location != nil
	if !locationKnown {
		location = time.UTC
	}
	parsed, err := ParseLocal(value, location)
	switch {
	case errors.Is(err, ErrLocalTimeHasOffset):
		v.reject(field, "envie o horário local do terminal sem offset, no formato "+LocalLayout)
	case err != nil:
		v.reject(field, "obrigatório, com o horário local do terminal no formato "+LocalLayout)
	}
	return parsed, err == nil && locationKnown
}

func (v *tripValidator) status(value string) Status {
	status := Status(value)
	if status != StatusScheduled && status != StatusCancelled {
		v.reject("status", "deve ser scheduled ou cancelled")
	}
	return status
}

func (v *tripValidator) updatedAt(value string) time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		v.reject("updated_at", "obrigatório, em RFC3339 com offset ou Z")
	}
	return parsed.UTC().Truncate(databasePrecision)
}

func isPrintableASCIIWithoutSpaces(value string, maxLength int) bool {
	if value == "" || len(value) > maxLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		if value[i] <= ' ' || value[i] > '~' {
			return false
		}
	}
	return true
}

func isUppercaseAlphanumeric(value string, maxLength int) bool {
	if value == "" || len(value) > maxLength {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}
