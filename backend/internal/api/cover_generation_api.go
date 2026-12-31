package api

import (
	"log"
	"net/http"

	"hermes/internal/activity"
	"hermes/internal/coverqueue"
	"hermes/internal/database"
)

// coverGenerationStatus combines persistent queue statistics
// with live background generation and reader activity state.
type coverGenerationStatus struct {
	database.CoverQueueStats
	Paused        bool `json:"paused"`
	ReaderBusy    bool `json:"readerBusy"`
	ActiveReaders int  `json:"activeReaders"`

	Failures []database.CoverFailure `json:"failures"`
}

// getCoverGenerationStatus reports current background
// generation statistics without inspecting cached files.
func (a *API) getCoverGenerationStatus(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	stats, err := database.GetCoverQueueStats(a.db)
	if err != nil {
		log.Printf("Cover generation statistics: %v", err)
		writeError(w, 500, "Unable to retrieve generation statistics")
		return
	}

	failures, err := database.ListCoverFailures(a.db)
	if err != nil {
		log.Printf("Cover generation failures: %v", err)
		writeError(w, 500, "Unable to retrieve generation statistics")
		return
	}

	writeJSON(w, 200, coverGenerationStatus{
		CoverQueueStats: stats,
		Paused:          coverqueue.Generation.Paused(),
		ReaderBusy:      activity.Reader.Busy(),
		ActiveReaders:   activity.Reader.Active(),
		Failures:        failures,
	})
}

// pauseCoverGeneration prevents new background jobs from
// being claimed while allowing active jobs to finish.
func (a *API) pauseCoverGeneration(
	w http.ResponseWriter,
	r *http.Request,
) {
	coverqueue.Generation.Pause()
	a.getCoverGenerationStatus(w, r)
}

// resumeCoverGeneration enables background processing.
func (a *API) resumeCoverGeneration(
	w http.ResponseWriter,
	r *http.Request,
) {
	coverqueue.Generation.Resume()
	a.getCoverGenerationStatus(w, r)
}

// retryCoverGeneration schedules failed generation jobs
// for another attempt without changing successful jobs.
func (a *API) retryCoverGeneration(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	count, err := database.RetryFailedCoverJobs(a.db)

	if err != nil {
		log.Printf("Retry cover generation: %v", err)
		writeError(w, 500, "Unable to retry failed covers")
		return
	}

	writeJSON(w, 200, map[string]int64{
		"retried": count,
	})
}
