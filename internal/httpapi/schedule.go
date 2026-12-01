package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

type dailyScheduleResponse struct {
	Garage string         `json:"garage"`
	Date   string         `json:"date"`
	Trips  []tripResponse `json:"trips"`
}

func parseScheduleDate(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, r.URL.Query().Get("date"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_date", "data inválida: use o formato AAAA-MM-DD", nil)
		return time.Time{}, false
	}
	return date, true
}

func dailySchedule(svc Service, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		date, ok := parseScheduleDate(w, r)
		if !ok {
			return
		}
		garageCode := r.PathValue("code")

		views, err := svc.DailySchedule(r.Context(), garageCode, date)
		if err != nil {
			writeServiceError(w, r, logger, err)
			return
		}
		trips := make([]tripResponse, 0, len(views))
		for _, view := range views {
			trips = append(trips, toTripResponse(view))
		}
		writeJSON(w, http.StatusOK, dailyScheduleResponse{Garage: garageCode, Date: date.Format(time.DateOnly), Trips: trips})
	}
}
