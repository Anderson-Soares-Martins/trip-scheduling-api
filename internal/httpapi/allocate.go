package httpapi

import (
	"log/slog"
	"net/http"
)

const (
	maxAllocateBodyBytes = 64 << 10
	allocateBodyShape    = `{"driver_registration": "...", "vehicle_prefix": "..."}`
)

type allocateRequest struct {
	DriverRegistration string `json:"driver_registration"`
	VehiclePrefix      string `json:"vehicle_prefix"`
}

func allocateTrip(svc Service, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request allocateRequest
		if err := decodeJSON(w, r, maxAllocateBodyBytes, &request); err != nil {
			writeInvalidBody(w, err, allocateBodyShape)
			return
		}

		view, err := svc.AllocateTrip(r.Context(), r.PathValue("id"), request.DriverRegistration, request.VehiclePrefix)
		if err != nil {
			writeServiceError(w, r, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, toTripResponse(view))
	}
}
