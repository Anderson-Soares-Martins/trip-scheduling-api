package domain

import "fmt"

type ErrorKind int

const (
	KindNotFound ErrorKind = iota + 1
	KindConflict
	KindInvalid
)

type Error struct {
	Kind    ErrorKind
	Code    string
	Message string
	Details map[string]string
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

func ErrTripNotFound(externalID string) *Error {
	return &Error{Kind: KindNotFound, Code: "trip_not_found", Message: fmt.Sprintf("viagem %s não existe", externalID)}
}

func ErrTripCancelled(externalID string) *Error {
	return &Error{Kind: KindConflict, Code: "trip_cancelled", Message: fmt.Sprintf("viagem %s está cancelada", externalID)}
}

func ErrDriverNotFound(registration string) *Error {
	return &Error{Kind: KindInvalid, Code: "driver_not_found", Message: fmt.Sprintf("motorista %s não existe", registration)}
}

func ErrVehicleNotFound(prefix string) *Error {
	return &Error{Kind: KindInvalid, Code: "vehicle_not_found", Message: fmt.Sprintf("veículo %s não existe", prefix)}
}

func ErrDriverGarageMismatch(registration string) *Error {
	return &Error{Kind: KindInvalid, Code: "driver_garage_mismatch", Message: fmt.Sprintf("motorista %s é de outra garagem", registration)}
}

func ErrVehicleGarageMismatch(prefix string) *Error {
	return &Error{Kind: KindInvalid, Code: "vehicle_garage_mismatch", Message: fmt.Sprintf("veículo %s é de outra garagem", prefix)}
}

func ErrVehicleConflict(prefix string) *Error {
	return &Error{Kind: KindConflict, Code: "vehicle_conflict", Message: fmt.Sprintf("veículo %s já está em outra viagem nesse horário", prefix)}
}

func ErrDriverConflict(registration, conflictingTrip string) *Error {
	return withConflictingTrip(&Error{
		Kind:    KindConflict,
		Code:    "driver_conflict",
		Message: fmt.Sprintf("motorista %s já está em outra viagem nesse horário", registration),
	}, conflictingTrip)
}

func ErrDriverRestViolation(registration, conflictingTrip string) *Error {
	return withConflictingTrip(&Error{
		Kind:    KindConflict,
		Code:    "driver_rest_violation",
		Message: fmt.Sprintf("motorista %s não teria o descanso mínimo entre as viagens", registration),
	}, conflictingTrip)
}

func withConflictingTrip(err *Error, conflictingTrip string) *Error {
	if conflictingTrip != "" {
		err.Details = map[string]string{"conflicting_trip": conflictingTrip}
	}
	return err
}

func ErrGarageNotFound(code string) *Error {
	return &Error{Kind: KindNotFound, Code: "garage_not_found", Message: fmt.Sprintf("garagem %s não existe", code)}
}
