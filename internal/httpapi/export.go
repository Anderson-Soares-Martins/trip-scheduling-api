package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
)

func exportSchedule(svc Service, logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		date, ok := parseScheduleDate(w, r)
		if !ok {
			return
		}
		garageCode := r.PathValue("code")

		file, err := svc.ExportSchedule(r.Context(), garageCode, date)
		if err != nil {
			writeServiceError(w, r, logger, err)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=us-ascii")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="schedule_%s_%s.txt"`, garageCode, date.Format("20060102")))
		w.Header().Set("Content-Length", strconv.Itoa(len(file)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(file)
	}
}
