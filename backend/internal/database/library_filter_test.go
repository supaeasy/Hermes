package database

import (
	"database/sql"
	"testing"

	"hermes/internal/scanner"
)

// newFilterTestDB creates two libraries containing overlapping
// titles for testing independent library filtering.
func newFilterTestDB(t *testing.T) (*sql.DB, scanner.Book, scanner.Book) {
	t.Helper()

	db := newLibraryTestDB(t)

	comic := testLibraryBook(
		DefaultLibraryID, "/test/comics", "Batman.cbz",
	)

	manga := testLibraryBook(
		"manga", "/test/manga", "Batman.cbz",
	)

	second := testLibraryBook(
		"manga", "/test/manga", "Naruto.cbr",
	)
	second.Format = "cbr"

	mustSyncLibrary(t, db, DefaultLibraryID, []scanner.Book{comic})
	mustSyncLibrary(t, db, "manga", []scanner.Book{manga, second})

	return db, comic, manga
}

// TestFilterBooksByLibrary verifies that each library returns
// only books belonging to its own collection.
func TestFilterBooksByLibrary(t *testing.T) {
	db, comic, _ := newFilterTestDB(t)

	result, err := ListBooks(
		db, "", "", 100, 0, "", DefaultLibraryID,
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 1 ||
		len(result.Books) != 1 ||
		result.Books[0].ID != comic.ID {
		t.Fatalf("Incorrect Comics results: %+v", result)
	}

	result, err = ListBooks(
		db, "", "", 100, 0, "", "manga",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 2 || len(result.Books) != 2 {
		t.Fatalf("Incorrect Manga results: %+v", result)
	}
}

// TestGlobalLibraryFilter verifies backwards compatibility
// when no specific library is selected.
func TestGlobalLibraryFilter(t *testing.T) {
	db, _, _ := newFilterTestDB(t)

	result, err := ListBooks(db, "", "", 100, 0)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 3 {
		t.Fatalf("Expected three books, got %d", result.Total)
	}
}

// TestLibrarySearchFilter verifies that searching does not
// return matching titles from other libraries.
func TestLibrarySearchFilter(t *testing.T) {
	db, _, manga := newFilterTestDB(t)

	result, err := ListBooks(
		db, "Batman", "", 100, 0, "", "manga",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 1 ||
		len(result.Books) != 1 ||
		result.Books[0].ID != manga.ID {
		t.Fatalf("Incorrect search results: %+v", result)
	}
}

// TestLibraryFormatFilter verifies that archive format and
// library selection can be combined.
func TestLibraryFormatFilter(t *testing.T) {
	db, _, _ := newFilterTestDB(t)

	result, err := ListBooks(
		db, "", "cbr", 100, 0, "", "manga",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 1 ||
		len(result.Books) != 1 ||
		result.Books[0].Format != "cbr" {
		t.Fatalf("Incorrect format results: %+v", result)
	}
}

// TestLibraryReadingStatusFilter verifies that reading status
// filtering remains isolated to the selected library.
func TestLibraryReadingStatusFilter(t *testing.T) {
	db, comic, manga := newFilterTestDB(t)

	for _, book := range []scanner.Book{comic, manga} {
		if err := UpdatePageCount(db, book.ID, 100); err != nil {
			t.Fatal(err)
		}

		if err := SaveProgress(db, book.ID, 25, false); err != nil {
			t.Fatal(err)
		}
	}

	result, err := ListBooks(
		db, "", "", 100, 0, "reading", "manga",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 1 ||
		len(result.Books) != 1 ||
		result.Books[0].ID != manga.ID {
		t.Fatalf("Incorrect reading results: %+v", result)
	}
}

// TestLibraryPagination verifies that pagination totals and
// returned records respect the selected library.
func TestLibraryPagination(t *testing.T) {
	db, _, _ := newFilterTestDB(t)

	first, err := ListBooks(
		db, "", "", 1, 0, "", "manga",
	)
	if err != nil {
		t.Fatal(err)
	}

	second, err := ListBooks(
		db, "", "", 1, 1, "", "manga",
	)
	if err != nil {
		t.Fatal(err)
	}

	if first.Total != 2 || second.Total != 2 ||
		len(first.Books) != 1 || len(second.Books) != 1 {
		t.Fatal("Incorrect pagination")
	}

	if first.Books[0].ID == second.Books[0].ID {
		t.Fatal("Pagination returned duplicate books")
	}
}

// TestUnknownLibraryFilter verifies that unknown library IDs
// return an empty result instead of the global collection.
func TestUnknownLibraryFilter(t *testing.T) {
	db, _, _ := newFilterTestDB(t)

	result, err := ListBooks(
		db, "", "", 100, 0, "", "unknown",
	)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 0 || len(result.Books) != 0 {
		t.Fatal("Unknown library returned books")
	}
}

func TestFilterBooksByLanguage(t *testing.T) {
	db, comic, manga := newFilterTestDB(t)

	if _, err := db.Exec(`
INSERT INTO book_metadata (book_id, title, language, source, source_modified, source_size)
SELECT id, title, CASE id WHEN ? THEN 'de' WHEN ? THEN 'en-US' ELSE '' END, 'filename', modified, size
FROM books`, comic.ID, manga.ID); err != nil {
		t.Fatal(err)
	}

	for language, want := range map[string]string{"de": comic.ID, "en": manga.ID} {
		result, err := ListBooks(db, "", "", 100, 0, "", "", language)
		if err != nil {
			t.Fatal(err)
		}

		if result.Total != 1 || result.Books[0].ID != want || len(result.Languages) != 2 {
			t.Fatalf("%s: %+v", language, result)
		}
	}

	// Manual metadata wins.
	if _, err := db.Exec(`INSERT INTO book_metadata_overrides (book_id, language) VALUES (?, 'Deutsch')`, manga.ID); err != nil {
		t.Fatal(err)
	}

	result, err := ListBooks(db, "", "", 100, 0, "", "", "de")
	if err != nil || result.Total != 2 || len(result.Languages) != 1 {
		t.Fatalf("%+v, %v", result, err)
	}
}
