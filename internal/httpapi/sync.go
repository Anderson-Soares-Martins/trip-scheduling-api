package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/service"
)

const (
	maxSyncTrips     = 1000
	maxSyncBodyBytes = 2 << 20
	syncBodyShape    = `{"trips": [...]}`
)

type syncRequest struct {
	Trips []syncTripItem `json:"trips"`
}

type syncTripItem struct {
	ExternalID  string `json:"external_id"`
	GarageCode  string `json:"garage_code"`
	LineCode    string `json:"line_code"`
	Origin      string `json:"origin"`
	Destination string `json:"destination"`
	Departure   string `json:"departure"`
	Arrival     string `json:"arrival"`
	Status      string `json:"status"`
	UpdatedAt   string `json:"updated_at"`
}

type syncResponse struct {
	Summary syncSummary  `json:"summary"`
	Results []syncResult `json:"results"`
}

type syncSummary struct {
	Received int `json:"received"`
	Created  int `json:"created"`
	Updated  int `json:"updated"`
	Ignored  int `json:"ignored"`
	Failed   int `json:"failed"`
}

type syncResult struct {
	Index             int          `json:"index"`
	ExternalID        string       `json:"external_id"`
	Outcome           string       `json:"outcome"`
	Reason            string       `json:"reason,omitempty"`
	AllocationRemoved bool         `json:"allocation_removed,omitempty"`
	Errors            []fieldError `json:"errors,omitempty"`
}

type fieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func syncTrips(svc Service, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request syncRequest
		if err := decodeJSON(w, r, maxSyncBodyBytes, &request); err != nil {
			writeInvalidBody(w, err, syncBodyShape)
			return
		}
		if request.Trips == nil {
			writeError(w, http.StatusBadRequest, "invalid_body", "corpo inválido: o campo trips é obrigatório", nil)
			return
		}
		if len(request.Trips) > maxSyncTrips {
			writeError(w, http.StatusBadRequest, "too_many_trips",
				fmt.Sprintf("o lote aceita no máximo %d viagens", maxSyncTrips),
				map[string]int{"max": maxSyncTrips, "received": len(request.Trips)})
			return
		}

		report, err := svc.SyncTrips(r.Context(), toTripInputs(request.Trips))
		if err != nil {
			writeInternalError(w, r, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, toSyncResponse(report))
	}
}

func toTripInputs(items []syncTripItem) []domain.TripInput {
	inputs := make([]domain.TripInput, len(items))
	for i, item := range items {
		inputs[i] = domain.TripInput(item)
	}
	return inputs
}

func toSyncResponse(report service.SyncReport) syncResponse {
	results := make([]syncResult, len(report.Results))
	for i, result := range report.Results {
		results[i] = syncResult{
			Index:             result.Index,
			ExternalID:        result.ExternalID,
			Outcome:           string(result.Outcome),
			Reason:            string(result.Reason),
			AllocationRemoved: result.AllocationRemoved,
			Errors:            toFieldErrors(result.Errors),
		}
	}
	return syncResponse{Summary: syncSummary(report.Summary), Results: results}
}

func toFieldErrors(errs []domain.FieldError) []fieldError {
	if len(errs) == 0 {
		return nil
	}
	converted := make([]fieldError, len(errs))
	for i, err := range errs {
		converted[i] = fieldError(err)
	}
	return converted
}
