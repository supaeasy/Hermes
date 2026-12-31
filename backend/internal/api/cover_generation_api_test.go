package api

import (
	"encoding/json"
	"testing"

	"hermes/internal/coverqueue"
	"hermes/internal/database"
)

// TestGenerationStatisticsAPI verifies that queue statistics
// reflect the current persistent generation state.
func TestGenerationStatisticsAPI(t *testing.T) {
	mux, db, book := newCoverStatusTestServer(t)

	if err := database.EnqueueCoverJob(
		db, book.ID, 0,
	); err != nil {
		t.Fatal(err)
	}

	response := libraryRequest(
		t, mux, "GET", "/api/covers/status", nil, 200,
	)

	var stats coverGenerationStatus

	if err := json.Unmarshal(
		response.Body.Bytes(), &stats,
	); err != nil {
		t.Fatal(err)
	}

	if stats.Total != 1 ||
		stats.Pending != 1 ||
		stats.Running != 0 ||
		stats.Completed != 0 ||
		stats.Failed != 0 {
		t.Fatalf("unexpected statistics: %+v", stats)
	}

	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("generation statistics must not be cached")
	}
}

// TestGenerationPauseResumeAPI verifies manual generation
// controls update the shared worker controller.
func TestGenerationPauseResumeAPI(t *testing.T) {
	mux := newLibraryTestServer(t)

	coverqueue.Generation.Resume()
	defer coverqueue.Generation.Resume()

	response := libraryRequest(
		t, mux, "POST", "/api/covers/pause", nil, 200,
	)

	var stats coverGenerationStatus

	if err := json.Unmarshal(
		response.Body.Bytes(), &stats,
	); err != nil {
		t.Fatal(err)
	}

	if !stats.Paused || !coverqueue.Generation.Paused() {
		t.Fatal("generation was not paused")
	}

	response = libraryRequest(
		t, mux, "POST", "/api/covers/resume", nil, 200,
	)

	if err := json.Unmarshal(
		response.Body.Bytes(), &stats,
	); err != nil {
		t.Fatal(err)
	}

	if stats.Paused || coverqueue.Generation.Paused() {
		t.Fatal("generation did not resume")
	}
}

// TestGenerationRetryAPI verifies failed jobs are returned
// to the persistent queue through the management endpoint.
func TestGenerationRetryAPI(t *testing.T) {
	mux, db, book := newCoverStatusTestServer(t)

	if err := database.EnqueueCoverJob(
		db, book.ID, 0,
	); err != nil {
		t.Fatal(err)
	}

	job, err := database.ClaimCoverJob(db)
	if err != nil {
		t.Fatal(err)
	}

	if err := database.FailCoverJob(
		db, job.ID, job.Attempts, "test failure",
	); err != nil {
		t.Fatal(err)
	}

	var status coverGenerationStatus

	if err := json.Unmarshal(
		libraryRequest(t, mux, "GET", "/api/covers/status", nil, 200).Body.Bytes(), &status,
	); err != nil {
		t.Fatal(err)
	}

	if len(status.Failures) != 1 || status.Failures[0].BookID != book.ID ||
		status.Failures[0].File != book.RelativePath || status.Failures[0].Error != "test failure" {
		t.Fatalf("failed comic was not named: %+v", status.Failures)
	}

	response := libraryRequest(
		t, mux, "POST", "/api/covers/retry", nil, 200,
	)

	var result map[string]int64

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if result["retried"] != 1 {
		t.Fatalf("unexpected retry result: %+v", result)
	}

	stats, err := database.GetCoverQueueStats(db)
	if err != nil {
		t.Fatal(err)
	}

	if stats.Pending != 1 || stats.Failed != 0 {
		t.Fatal("failed job was not requeued")
	}
}

// TestGenerationControlMethods verifies read-only HTTP
// requests cannot change background generation state.
func TestGenerationControlMethods(t *testing.T) {
	mux := newLibraryTestServer(t)

	for _, endpoint := range []string{
		"/api/covers/pause",
		"/api/covers/resume",
		"/api/covers/retry",
	} {
		libraryRequest(
			t, mux, "GET", endpoint, nil, 405,
		)
	}
}
