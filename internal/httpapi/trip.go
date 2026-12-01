package httpapi

import (
	"time"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

type tripResponse struct {
	ExternalID       string              `json:"external_id"`
	LineCode         string              `json:"line_code"`
	Origin           terminalResponse    `json:"origin"`
	Destination      terminalResponse    `json:"destination"`
	Departure        string              `json:"departure"`
	Arrival          string              `json:"arrival"`
	Status           string              `json:"status"`
	AllocationStatus string              `json:"allocation_status"`
	Allocation       *allocationResponse `json:"allocation"`
}

type terminalResponse struct {
	Code string `json:"code"`
	City string `json:"city"`
}

type allocationResponse struct {
	DriverRegistration string `json:"driver_registration"`
	DriverName         string `json:"driver_name"`
	VehiclePrefix      string `json:"vehicle_prefix"`
}

func toTripResponse(view domain.TripView) tripResponse {
	response := tripResponse{
		ExternalID:       view.ExternalID,
		LineCode:         view.LineCode,
		Origin:           terminalResponse{Code: view.Origin.Code, City: view.Origin.City},
		Destination:      terminalResponse{Code: view.Destination.Code, City: view.Destination.City},
		Departure:        view.LocalDeparture().Format(time.RFC3339),
		Arrival:          view.LocalArrival().Format(time.RFC3339),
		Status:           string(view.Status),
		AllocationStatus: view.AllocationStatus(),
	}
	if view.Allocation != nil {
		allocation := allocationResponse(*view.Allocation)
		response.Allocation = &allocation
	}
	return response
}
