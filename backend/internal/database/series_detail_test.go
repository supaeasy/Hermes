package database

import (
	"database/sql"
	"errors"
	"reflect"
	"testing"
)

// TestSeriesDetail verifies natural ordering, reading
// progress and automatic next-book selection.
func TestSeriesDetail(t *testing.T) {
	db, metadata := createSeriesContextTestBook(t)

	series := SeriesRecord{
		ID:        "detail-series",
		LibraryID: "default",
		Name:      "Batman",
		Publisher: "DC",
	}

	numbers := []string{"10", "2", "1", "2A", "3"}

	for _, number := range numbers {
		bookID := "issue-" + number

		_, err := db.Exec(`
INSERT INTO books (
    id, title, path, relative_path,
    format, size, modified, library_id
)
VALUES (?, ?, ?, ?, 'cbz', ?, ?, 'default')
`,
			bookID,
			"Batman "+number,
			"Batman-"+number+".cbz",
			"Batman-"+number+".cbz",
			metadata.SourceSize,
			metadata.SourceModified,
		)

		if err != nil {
			t.Fatal(err)
		}

		item := metadata
		item.BookID = bookID
		item.Series = "Batman"
		item.Number = number

		context := sampleSeriesContext(bookID)
		context.NumberKind = "issue"

		if err := SavePreparedMetadata(
			db, item, context, &series,
		); err != nil {
			t.Fatal(err)
		}
	}

	result, err := GetSeriesDetail(db, series.ID)
	if err != nil {
		t.Fatal(err)
	}

	actual := make([]string, 0)

	for _, book := range result.Books {
		actual = append(actual, book.Number)
	}

	expected := []string{"1", "2", "2A", "3", "10"}

	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("incorrect reading order: %v", actual)
	}

	if result.BookCount != 5 ||
		result.CoverBookID != "issue-1" ||
		result.NextBookID != "issue-1" {
		t.Fatalf("incorrect initial detail: %+v", result)
	}

	// Complete issue 1 and begin issue 3.
	_, err = db.Exec(`
INSERT INTO reading_progress (
    book_id, current_page, completed
)
VALUES
    ('issue-1', 20, 1),
    ('issue-3', 5, 0)
`)

	if err != nil {
		t.Fatal(err)
	}

	result, err = GetSeriesDetail(db, series.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.CompletedCount != 1 ||
		result.ReadingCount != 1 ||
		result.NextBookID != "issue-3" {
		t.Fatal("incorrect continue-reading selection")
	}

	// Complete every available issue.
	_, err = db.Exec(`
INSERT INTO reading_progress (
    book_id, current_page, completed
)
SELECT book_id, 20, 1
FROM series_books
WHERE series_id = ?
ON CONFLICT(book_id) DO UPDATE SET
    completed = 1
`, series.ID)

	if err != nil {
		t.Fatal(err)
	}

	result, err = GetSeriesDetail(db, series.ID)
	if err != nil {
		t.Fatal(err)
	}

	if result.CompletedCount != 5 ||
		result.ReadingCount != 0 ||
		result.NextBookID != "" {
		t.Fatal("completed series state is incorrect")
	}
}

// TestSeriesDetailMissing verifies unknown series return
// the expected not-found error.
func TestSeriesDetailMissing(t *testing.T) {
	db, _ := createSeriesContextTestBook(t)

	_, err := GetSeriesDetail(db, "missing-series")

	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("incorrect missing series error: %v", err)
	}
}

// TestSeriesOfBook finds the series of the current file only.
func TestSeriesOfBook(t *testing.T) {
	db, metadata, series := createSeriesMembershipTest(t)

	if err := SavePreparedMetadata(
		db, metadata, sampleSeriesContext(metadata.BookID), &series,
	); err != nil {
		t.Fatal(err)
	}

	check := func(bookID, expected string) {
		t.Helper()

		if id, err := SeriesOfBook(db, bookID); err != nil || id != expected {
			t.Fatalf("got %q, %v; want %q", id, err, expected)
		}
	}

	check(metadata.BookID, series.ID)
	check("unknown", "")

	if _, err := db.Exec(`UPDATE books SET modified = modified + 1`); err != nil {
		t.Fatal(err)
	}

	check(metadata.BookID, "")
}
