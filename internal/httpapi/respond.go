package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/Anderson-Soares-Martins/trip-scheduling-api/internal/domain"
)

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	writeJSON(w, status, errorEnvelope{Error: errorBody{Code: code, Message: message, Details: details}})
}

func writeInternalError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	writeError(w, http.StatusInternalServerError, "internal_error", "erro interno", nil)
}

var errTrailingData = errors.New("body has data after the JSON value")

func decodeJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errTrailingData
	}
	return nil
}

func writeInvalidBody(w http.ResponseWriter, err error, expected string) {
	var (
		tooLarge  *http.MaxBytesError
		wrongType *json.UnmarshalTypeError
	)
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusBadRequest, "invalid_body",
			fmt.Sprintf("corpo inválido: maior que %d bytes", tooLarge.Limit), nil)
	case errors.As(err, &wrongType):
		writeError(w, http.StatusBadRequest, "invalid_body",
			fmt.Sprintf("corpo inválido: o campo %s não aceita %s", wrongType.Field, wrongType.Value),
			map[string]string{"field": wrongType.Field})
	default:
		writeError(w, http.StatusBadRequest, "invalid_body", "corpo inválido: esperado JSON no formato "+expected, nil)
	}
}

var statusByKind = map[domain.ErrorKind]int{
	domain.KindNotFound: http.StatusNotFound,
	domain.KindConflict: http.StatusConflict,
	domain.KindInvalid:  http.StatusUnprocessableEntity,
}

func writeServiceError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var domainErr *domain.Error
	if !errors.As(err, &domainErr) {
		writeInternalError(w, r, logger, err)
		return
	}
	status, known := statusByKind[domainErr.Kind]
	if !known {
		writeInternalError(w, r, logger, err)
		return
	}
	var details any
	if len(domainErr.Details) > 0 {
		details = domainErr.Details
	}
	writeError(w, status, domainErr.Code, domainErr.Message, details)
}
