package database

import (
	"context"
	"testing"
)

// Reading a translated collection reads the originals kept as comics of
// their own, also when they were linked after reading.
func TestCollectionReadsItsOriginals(t *testing.T) {
	db, metadata := createSeriesContextTestBook(t)

	if err := CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}

	// Comics of a mixed library count as well.
	if _, err := db.Exec(`UPDATE libraries SET type = 'mixed'`); err != nil {
		t.Fatal(err)
	}

	for _, book := range []struct{ id, series, number string }{
		{"one", "Dial H", "1"}, {"two", "Dial H", "2"}, {"three", "Dial H", "3"},
		{"band1", "Bei Anruf Held", "1"}, {"band2", "Bei Anruf Held", "2"},
	} {
		if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?, ?, ?, ?, 'cbz', 1024, 200, 20, 'default')
`, book.id, book.id, "/"+book.id+".cbz", book.id+".cbz"); err != nil {
			t.Fatal(err)
		}

		start := 2012
		series := SeriesRecord{ID: book.series, LibraryID: "default", Name: book.series, Publisher: "DC", StartYear: &start}

		item := metadata
		item.BookID, item.Series, item.Number = book.id, book.series, book.number

		if err := SavePreparedMetadata(db, item, sampleSeriesContext(book.id), &series); err != nil {
			t.Fatal(err)
		}
	}

	link := func(collection, number string) {
		t.Helper()
		if _, err := db.Exec(`
INSERT OR IGNORE INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES (?1, 'Test', 'test', 200, 1024);
`, collection); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
VALUES (?1, ?2, ?2, json_object('series', 'Dial H', 'number', ?2, 'numberKind', 'issue', 'publisher', 'DC', 'startYear', 2012))
`, collection, number); err != nil {
			t.Fatal(err)
		}
		if _, err := ReconcileChronologyMatches(db); err != nil {
			t.Fatal(err)
		}
	}

	check := func(step, want string) {
		t.Helper()
		var got string
		if err := db.QueryRow(`
SELECT COALESCE(group_concat(book_id, ' '), '') FROM (
    SELECT book_id FROM user_reading_progress WHERE completed = 1 ORDER BY book_id)
`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("%s: read %q, want %q", step, got, want)
		}
	}

	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	link("band1", "1")
	do(SaveProgressForUser("owner", db, "band1", 5, false))
	check("started", "")

	// An original already begun is finished too.
	do(SaveProgressForUser("owner", db, "one", 2, false))
	do(MarkCompletedForUser("owner", db, "band1"))
	check("finished", "band1 one")

	link("band1", "2")
	check("linked later", "band1 one two")

	do(ResetProgressForUser("owner", db, "two"))
	link("band2", "3")
	check("unread by hand stays unread", "band1 one")

	// A moved file keeps what belongs together.
	do(MoveBook(context.Background(), db, "band1", "moved", "/moved.cbz", "moved.cbz", "moved"))
	do(MarkCompletedForUser("owner", db, "moved"))
	check("moved", "moved one two")

	link("band2", "2")
	do(MarkCompletedForUser("owner", db, "band2"))
	check("both", "band2 moved one three two")

	do(ResetProgressForUser("owner", db, "band2"))
	check("still in the other collection", "moved one two")

	do(ResetProgressForUser("owner", db, "moved"))
	check("opened before", "one")
}
