package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"hermes/internal/database"
)

// createSeriesAPIFixture prepares an isolated database
// containing a series with three numbered issues.
func createSeriesAPIFixture(t *testing.T) *http.ServeMux {
	t.Helper()

	db, err := database.Open(
		filepath.Join(t.TempDir(), "hermes.db"),
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	series := database.SeriesRecord{
		ID:        "test-series",
		LibraryID: "default",
		Name:      "Batman",
		Publisher: "DC",
	}

	for _, number := range []string{"10", "1", "2"} {
		id := "book-" + number

		_, err := db.Exec(`
INSERT INTO books (
    id, title, path, relative_path,
    format, size, modified, library_id
)
VALUES (?, ?, ?, ?, 'cbz', 100, 200, 'default')
`, id, "Batman "+number, id+".cbz", id+".cbz")

		if err != nil {
			t.Fatal(err)
		}

		metadata := database.BookMetadata{
			BookID:         id,
			Title:          "Batman " + number,
			Series:         "Batman",
			Number:         number,
			Source:         database.MetadataSourceFilename,
			SourceModified: 200,
			SourceSize:     100,
		}

		context := database.BookSeriesContext{
			BookID:     id,
			NumberKind: "issue",
		}

		// A single German book puts the series in both languages.
		metadata.Language = map[string]string{"10": "de", "1": "English"}[number]

		if err := database.SavePreparedMetadata(
			db, metadata, context, &series,
		); err != nil {
			t.Fatal(err)
		}
	}

	mux := http.NewServeMux()
	New(db).registerPrivate(mux)

	return mux
}

// TestSeriesListAPI verifies series browsing and filtering.
func TestSeriesListAPI(t *testing.T) {
	mux := createSeriesAPIFixture(t)

	for _, test := range []struct {
		url   string
		total int
	}{
		{"/api/series", 1},
		{"/api/series?search=Batman", 1},
		{"/api/series?search=Superman", 0},
		{"/api/series?libraryId=default", 1},
		{"/api/series?libraryId=missing", 0},
		{"/api/series?language=de&search=Batman", 1},
		{"/api/series?language=en", 1},
		{"/api/series?language=fr", 0},
	} {
		request := httptest.NewRequest("GET", test.url, nil)
		response := httptest.NewRecorder()

		mux.ServeHTTP(response, request)

		if response.Code != 200 {
			t.Fatalf("unexpected status: %d", response.Code)
		}

		var result database.SeriesListResult

		if err := json.Unmarshal(
			response.Body.Bytes(), &result,
		); err != nil {
			t.Fatal(err)
		}

		if result.Total != test.total || len(result.Series) != test.total {
			t.Fatalf("incorrect result for %s", test.url)
		}

		// Filtered series keep all their books.
		if test.total == 1 && (result.Series[0].BookCount != 3 ||
			strings.Join(result.Languages, " ") != "de en") {
			t.Fatalf("incorrect series for %s: %+v", test.url, result)
		}
	}
}

// TestSeriesDetailAPI verifies natural reading order
// and reader-compatible book records.
func TestSeriesDetailAPI(t *testing.T) {
	mux := createSeriesAPIFixture(t)

	request := httptest.NewRequest(
		"GET", "/api/series/test-series", nil,
	)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != 200 {
		t.Fatalf("unexpected status: %d", response.Code)
	}

	var result database.SeriesDetail

	if err := json.Unmarshal(
		response.Body.Bytes(), &result,
	); err != nil {
		t.Fatal(err)
	}

	if len(result.Books) != 3 ||
		result.BookCount != 3 ||
		result.NextBookID != "book-1" {
		t.Fatal("incorrect series detail")
	}

	expected := []string{"1", "2", "10"}

	for i, number := range expected {
		if result.Books[i].Number != number {
			t.Fatal("incorrect reading order")
		}
	}
}

// TestSeriesMissingAPI verifies unknown series return 404.
func TestSeriesMissingAPI(t *testing.T) {
	mux := createSeriesAPIFixture(t)

	request := httptest.NewRequest(
		"GET", "/api/series/missing", nil,
	)

	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)

	if response.Code != 404 {
		t.Fatalf("expected 404, got %d", response.Code)
	}
}
