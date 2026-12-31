package api

import (
	"log"
	"net/http"

	"hermes/internal/coverid"
	"hermes/internal/database"
)

// SetCoverRecognition attaches the optional background worker.
// Must be called before the HTTP server starts.
func (a *API) SetCoverRecognition(worker *coverid.Worker) {
	a.coverRecognition = worker
}

// coverRecognitionStatus reports progress to administrators.
func (a *API) coverRecognitionStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if a.coverRecognition == nil {
		writeJSON(w, 200, coverid.Status{
			State:     coverid.StateOff,
			Intensive: []string{},
			Message:   "Set HERMES_COVER_RECOGNITION=1 and download the comic catalog under Settings, Databases.",
		})
		return
	}

	status, err := a.coverRecognition.Status()
	if err != nil {
		log.Printf("Cover recognition status: %v", err)
		writeError(w, 500, "Unable to retrieve recognition status")
		return
	}

	writeJSON(w, 200, status)
}

// controlCoverRecognition runs an action and returns the new status.
func (a *API) controlCoverRecognition(
	action func(*coverid.Worker) error,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.coverRecognition == nil {
			writeError(w, 409, "Cover recognition is not enabled")
			return
		}

		if err := action(a.coverRecognition); err != nil {
			log.Printf("Cover recognition control: %v", err)
			writeError(w, 500, "Unable to change cover recognition")
			return
		}

		a.coverRecognitionStatus(w, r)
	}
}

// checkIntensively starts the intensive check of the comic ?book= or of
// all comics that were not identified.
func (a *API) checkIntensively(w http.ResponseWriter, r *http.Request) {
	a.controlCoverRecognition(func(worker *coverid.Worker) error {
		return worker.CheckIntensively(r.Context(), r.URL.Query().Get("book"))
	})(w, r)
}

// rejectSuggestion leaves the comic ?book= unidentified.
func (a *API) rejectSuggestion(w http.ResponseWriter, r *http.Request) {
	a.controlCoverRecognition(func(*coverid.Worker) error {
		return database.RejectCoverSuggestion(r.Context(), a.db, r.URL.Query().Get("book"))
	})(w, r)
}

// coverRecognitionResults lists identified comics, or with
// ?status=unmatched the ones that need attention.
func (a *API) coverRecognitionResults(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	if a.coverRecognition == nil {
		writeJSON(w, 200, []any{})
		return
	}

	entries, err := a.coverRecognition.Results(
		r.Context(),
		r.URL.Query().Get("status") != "unmatched",
	)

	if err != nil {
		log.Printf("Cover recognition results: %v", err)
		writeError(w, 500, "Unable to retrieve recognition results")
		return
	}

	writeJSON(w, 200, entries)
}
