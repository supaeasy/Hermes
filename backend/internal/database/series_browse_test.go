package database

import (
	"slices"
	"testing"
)

// createBrowsableSeries creates a series with current
// metadata and a valid membership for browsing tests.
func createBrowsableSeries(
	t *testing.T,
) (*SeriesSummary, func()) {
	t.Helper()

	db, metadata := createSeriesContextTestBook(t)
	context := sampleSeriesContext(metadata.BookID)

	series := SeriesRecord{
		ID:        "browse-series",
		LibraryID: "default",
		Name:      "Batman",
		Publisher: "DC",
	}

	if err := SavePreparedMetadata(
		db, metadata, context, &series,
	); err != nil {
		t.Fatal(err)
	}

	result, err := ListSeries(db, "default", "", 48, 0)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 1 || len(result.Series) != 1 {
		t.Fatal("incorrect series count")
	}

	item := result.Series[0]

	if item.ID != series.ID ||
		item.Name != "Batman" ||
		item.Publisher != "DC" ||
		item.BookCount != 1 ||
		item.CoverBookID != metadata.BookID ||
		item.CompletedCount != 0 {
		t.Fatalf("incorrect series summary: %+v", item)
	}

	// Verify search, library filtering and pagination.
	for _, query := range []struct {
		library string
		search  string
		offset  int
		total   int
		count   int
	}{
		{"default", "BATMAN", 0, 1, 1},
		{"default", "Superman", 0, 0, 0},
		{"missing-library", "", 0, 0, 0},
		{"default", "", 1, 1, 0},
		{"", "", 0, 1, 1},
	} {
		page, err := ListSeries(
			db, query.library, query.search, 48, query.offset,
		)

		if err != nil {
			t.Fatal(err)
		}

		if page.Total != query.total ||
			len(page.Series) != query.count {
			t.Fatalf("incorrect filtered result: %+v", page)
		}
	}

	// Verify completed reading progress.
	_, err = db.Exec(`
INSERT INTO reading_progress (
    book_id, current_page, completed
)
VALUES (?, 12, 1)
`, metadata.BookID)

	if err != nil {
		t.Fatal(err)
	}

	result, err = ListSeries(db, "default", "", 48, 0)

	if err != nil {
		t.Fatal(err)
	}

	if len(result.Series) != 1 ||
		result.Series[0].CompletedCount != 1 {
		t.Fatal("completed reading progress missing")
	}

	// Verify changed archives invalidate browsing membership.
	_, err = db.Exec(`
UPDATE books
SET modified = modified + 1
WHERE id = ?
`, metadata.BookID)

	if err != nil {
		t.Fatal(err)
	}

	result, err = ListSeries(db, "default", "", 48, 0)

	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 0 || len(result.Series) != 0 {
		t.Fatal("stale membership was exposed")
	}

	return &item, func() {}
}

// TestSeriesBrowsing verifies current series summaries,
// filters, pagination, progress and stale membership exclusion.
func TestSeriesBrowsing(t *testing.T) {
	createBrowsableSeries(t)
}

// Started series have something read and something left, the last
// read one first, and only for the account that read it.
func TestStartedSeries(t *testing.T) {
	db, metadata := createSeriesContextTestBook(t)

	if err := CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}

	// Page and finished state of two comics per series, page 0 is unread.
	for i, item := range []struct {
		id       string
		page     int
		finished bool
		both     bool
	}{
		{"unread", 0, false, false},
		{"older", 20, true, false},
		{"finished", 20, true, true},
		{"newer", 3, false, false},
	} {
		series := SeriesRecord{ID: item.id, LibraryID: "default", Name: item.id, Publisher: "DC"}

		for _, number := range []string{"1", "2"} {
			id := item.id + number

			if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?, ?, ?, ?, 'cbz', 100, 200, 20, 'default')
`, id, id, "/"+id+".cbz", id+".cbz"); err != nil {
				t.Fatal(err)
			}

			book := metadata
			book.BookID, book.Series, book.Number, book.SourceSize = id, item.id, number, 100

			context := sampleSeriesContext(id)
			context.NumberKind = "issue"

			if err := SavePreparedMetadata(db, book, context, &series); err != nil {
				t.Fatal(err)
			}

			if item.page == 0 || (number == "2" && !item.both) {
				continue
			}

			if _, err := db.Exec(`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed, updated_at)
VALUES ('owner', ?, ?, ?, ?)
`, id, item.page, item.finished, 1000+i); err != nil {
				t.Fatal(err)
			}
		}
	}

	for _, check := range []struct {
		user, search string
		limit        int
		want         []string
		total        int
	}{
		{"owner", "", 10, []string{"newer", "older"}, 2},
		{"owner", "", 1, []string{"newer"}, 2},
		{"owner", "old", 10, []string{"older"}, 1},
		{"other", "", 10, nil, 0},
	} {
		result, err := ListSeriesForUser(check.user, db, "", check.search, check.limit, 0, true)
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, series := range result.Series {
			got = append(got, series.ID)
		}

		if !slices.Equal(got, check.want) || result.Total != check.total {
			t.Fatalf("%+v: got %v of %d", check, got, result.Total)
		}
	}
}
