package httpapi

import (
	"encoding/json"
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
	Trips []json.RawMessage `json:"trips"`
}

type syncItem struct {
	input  domain.TripInput
	errors []fieldError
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

		items := make([]syncItem, len(request.Trips))
		inputs := make([]domain.TripInput, 0, len(request.Trips))
		for i, raw := range request.Trips {
			items[i] = decodeSyncItem(raw)
			if len(items[i].errors) == 0 {
				inputs = append(inputs, items[i].input)
			}
		}

		report, err := svc.SyncTrips(r.Context(), inputs)
		if err != nil {
			writeInternalError(w, r, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, toSyncResponse(items, report))
	}
}

func decodeSyncItem(raw json.RawMessage) syncItem {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return syncItem{errors: []fieldError{{
			Field:   "item",
			Message: "deve ser um objeto com os campos da viagem; recebido " + describeJSONValue(raw),
		}}}
	}

	var item syncItem
	targets := []struct {
		name  string
		value *string
	}{
		{"external_id", &item.input.ExternalID},
		{"garage_code", &item.input.GarageCode},
		{"line_code", &item.input.LineCode},
		{"origin", &item.input.Origin},
		{"destination", &item.input.Destination},
		{"departure", &item.input.Departure},
		{"arrival", &item.input.Arrival},
		{"status", &item.input.Status},
		{"updated_at", &item.input.UpdatedAt},
	}
	for _, target := range targets {
		value, present := fields[target.name]
		if !present {
			continue
		}
		if err := json.Unmarshal(value, target.value); err != nil {
			item.errors = append(item.errors, fieldError{
				Field:   target.name,
				Message: "deve ser texto; recebido " + describeJSONValue(value),
			})
		}
	}
	return item
}

func describeJSONValue(raw json.RawMessage) string {
	switch raw[0] {
	case '"':
		return "texto"
	case '{':
		return "objeto"
	case '[':
		return "lista"
	case 't', 'f':
		return "booleano"
	case 'n':
		return "nulo"
	default:
		return "número"
	}
}

func toSyncResponse(items []syncItem, report service.SyncReport) syncResponse {
	results := make([]syncResult, len(items))
	processed := report.Results
	for i, item := range items {
		if len(item.errors) > 0 {
			results[i] = syncResult{
				Index:      i,
				ExternalID: item.input.ExternalID,
				Outcome:    string(service.OutcomeFailed),
				Errors:     item.errors,
			}
			continue
		}
		result := processed[0]
		processed = processed[1:]
		results[i] = syncResult{
			Index:             i,
			ExternalID:        result.ExternalID,
			Outcome:           string(result.Outcome),
			Reason:            string(result.Reason),
			AllocationRemoved: result.AllocationRemoved,
			Errors:            toFieldErrors(result.Errors),
		}
	}

	summary := syncSummary(report.Summary)
	summary.Received = len(items)
	summary.Failed += len(items) - len(report.Results)
	return syncResponse{Summary: summary, Results: results}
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
