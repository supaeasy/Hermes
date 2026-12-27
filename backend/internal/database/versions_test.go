package database

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

// Two files of the same issue form one entry in every list, count as
// one match, share the finished state and leave nothing behind when one
// of them is deleted.
func TestBookVersions(t *testing.T) {
	db, metadata := createSeriesContextTestBook(t)

	if err := CreateFirstAdministrator(db, "owner", "owner", "fixture"); err != nil {
		t.Fatal(err)
	}

	series := SeriesRecord{ID: "flash", LibraryID: "default", Name: "Flash", Publisher: "DC"}

	for _, book := range []struct {
		id, number string
		size       int64
	}{{"small", "005", 100}, {"large", "5", 900}, {"german", "5", 950}, {"six", "6", 500}} {
		if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?, ?, ?, ?, 'cbz', ?, 200, 20, 'default')
`, book.id, book.id, "/"+book.id+".cbz", book.id+".cbz", book.size); err != nil {
			t.Fatal(err)
		}

		item := metadata
		item.BookID, item.Series, item.Number, item.SourceSize = book.id, "Flash", book.number, book.size

		context := sampleSeriesContext(book.id)
		context.NumberKind = "issue"

		if err := SavePreparedMetadata(db, item, context, &series); err != nil {
			t.Fatal(err)
		}
	}

	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}

	exec(`INSERT INTO book_metadata_overrides (book_id, language) VALUES ('german', 'de')`)

	// The books of the series as "id versions finished".
	list := func() string {
		t.Helper()
		detail, err := GetSeriesDetailForUser("owner", db, "flash")
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, book := range detail.Books {
			got = append(got, fmt.Sprintf("%s%d%t", book.ID, book.Versions, book.Completed))
		}

		all, err := ListBooksForUser("owner", db, "", "", 100, 0)
		// The fixture adds a book without a series.
		if err != nil || all.Total != len(got)+1 || len(all.Books) != all.Total {
			t.Fatalf("library: %+v %v", all, err)
		}

		recent, err := RecentlyAddedForUser("owner", db, 100)
		if err != nil || len(recent) != all.Total {
			t.Fatalf("recently added: %+v %v", recent, err)
		}

		summary, err := ListSeriesForUser("owner", db, "", "", 100, 0, false)
		if err != nil || len(summary.Series) != 1 || summary.Series[0].BookCount != len(got) {
			t.Fatalf("series: %+v %v", summary, err)
		}

		universe, err := ListUniverseBooksForUser("owner", db, UnclassifiedUniverseID, "", 100, 0)
		if err != nil || universe.Total != all.Total || len(universe.Books) != all.Total {
			t.Fatalf("universe: %+v %v", universe, err)
		}

		universes, err := ListUniversesForUser("owner", db)
		if err != nil || universes[len(universes)-1].BookCount != all.Total {
			t.Fatalf("universes: %+v %v", universes, err)
		}

		return fmt.Sprint(got)
	}

	exec(`DELETE FROM comic_universe_memberships`)

	if got := list(); got != "[german0false large2false six0false]" {
		t.Fatalf("largest file first: %s", got)
	}

	candidates, err := loadComicMatchCandidates(db)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range candidates {
		if candidate.BookID == "small" {
			t.Fatal("both versions are candidates for a match")
		}
	}

	if err := SaveProgressForUser("owner", db, "small", 3, false); err != nil {
		t.Fatal(err)
	}

	if got := list(); got != "[small2false german0false six0false]" {
		t.Fatalf("version being read: %s", got)
	}

	versions, err := BookVersionsForUser("owner", db, "large")
	if err != nil || len(versions) != 2 || versions[0].ID != "small" || versions[1].ID != "large" {
		t.Fatalf("versions: %+v %v", versions, err)
	}

	if single, err := BookVersionsForUser("owner", db, "series-test"); err != nil || len(single) != 1 {
		t.Fatalf("single file: %+v %v", single, err)
	}

	completed := func() string {
		t.Helper()
		var got string
		if err := db.QueryRow(`SELECT COALESCE(group_concat(book_id || completed, ' '), '')
FROM (SELECT * FROM user_reading_progress ORDER BY book_id)`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	if err := MarkCompletedForUser("owner", db, "small"); err != nil {
		t.Fatal(err)
	}
	if got := completed(); got != "large1 small1" {
		t.Fatalf("finished: %s", got)
	}

	if err := ResetProgressForUser("owner", db, "large"); err != nil {
		t.Fatal(err)
	}
	if got := completed(); got != "" {
		t.Fatalf("unread: %s", got)
	}

	// A favourite is the issue, whichever version stands for it.
	favourites := func(user string) string {
		t.Helper()
		marked, err := ListBooksForUser(user, db, "", "", 100, 0, "", "", "", "", "1")
		if err != nil || marked.Total != len(marked.Books) {
			t.Fatalf("favourites: %+v %v", marked, err)
		}

		var got []string
		for _, book := range marked.Books {
			if !book.Favourite {
				t.Fatalf("no mark on %s", book.ID)
			}
			got = append(got, book.ID)
		}

		detail, err := GetSeriesDetailForUser(user, db, "flash")
		if err != nil {
			t.Fatal(err)
		}
		for _, book := range detail.Books {
			if book.Favourite != slices.Contains(got, book.ID) {
				t.Fatalf("mark of %s in the series: %t", book.ID, book.Favourite)
			}
		}

		return fmt.Sprint(got)
	}

	favourite := func(user, id string, value bool) {
		t.Helper()
		if err := SetFavouriteForUser(user, db, id, value); err != nil {
			t.Fatal(err)
		}
	}

	exec(`INSERT INTO users (id, username, password_hash, role) VALUES ('reader', 'reader', 'fixture', 'reader')`)

	favourite("owner", "small", true)
	favourite("owner", "small", true)
	favourite("reader", "six", true)
	if got := favourites("owner") + favourites("reader"); got != "[large][six]" {
		t.Fatalf("favourites: %s", got)
	}

	favourite("owner", "large", false)
	if got := favourites("owner") + favourites("reader"); got != "[][six]" {
		t.Fatalf("favourites after removal: %s", got)
	}

	favourite("owner", "small", true)
	favourite("reader", "small", true)
	favourite("reader", "large", true)

	// Everything of the deleted version moves to the other one.
	exec(`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed) VALUES ('owner', 'small', 20, 1), ('owner', 'large', 2, 0);
INSERT INTO book_metadata_overrides (book_id, writer) VALUES ('small', 'By hand');
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('small', '` + ManualContents + `', 'x', 200, 100), ('large', 'automatic', 'x', 200, 900);
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
VALUES ('small', 1, 'k', '{"series":"Hand"}'), ('large', 1, 'k', '{"series":"Auto"}'), ('large', 2, 'k', '{"series":"Auto"}');
INSERT INTO reading_timelines (id, name) VALUES ('list', 'List');
INSERT INTO reading_timeline_entries (id, timeline_id, book_id, position, title) VALUES ('entry', 'list', 'small', 0, 'Flash');
`)

	if err := DeleteVersion(context.Background(), db, "small", "large"); err != nil {
		t.Fatal(err)
	}

	if got := completed(); got != "large1" {
		t.Fatalf("progress after deletion: %s", got)
	}

	if got := favourites("owner") + favourites("reader"); got != "[large][large six]" {
		t.Fatalf("favourites after deletion: %s", got)
	}

	// A comic that moves or turns out to be a copy keeps the mark.
	if err := MoveBook(context.Background(), db, "large", "moved", "/moved.cbz", "moved.cbz", "moved"); err != nil {
		t.Fatal(err)
	}
	var marked string
	if err := db.QueryRow(`SELECT group_concat(book_id) FROM user_favourites WHERE user_id = 'owner'`).Scan(&marked); err != nil || marked != "moved" {
		t.Fatalf("favourite after a move: %s %v", marked, err)
	}
	if err := MoveBook(context.Background(), db, "moved", "large", "/large.cbz", "large.cbz", "large"); err != nil {
		t.Fatal(err)
	}
	if err := RetireBook(context.Background(), db, "six", "german"); err != nil {
		t.Fatal(err)
	}
	if got := favourites("reader"); got != "[german large]" {
		t.Fatalf("favourites after a copy: %s", got)
	}
	exec(`UPDATE books SET available = 1 WHERE id = 'six'`)

	var kept string
	if err := db.QueryRow(`
SELECT (SELECT writer FROM book_metadata_overrides WHERE book_id = 'large') || ' ' ||
    (SELECT source || source_size FROM collected_editions WHERE book_id = 'large') || ' ' ||
    (SELECT group_concat(book_id || reference_json) FROM collected_edition_issues) || ' ' ||
    (SELECT book_id FROM reading_timeline_entries) || ' ' ||
    (SELECT COUNT(*) FROM books WHERE id = 'small')
`).Scan(&kept); err != nil {
		t.Fatal(err)
	}

	if want := `By hand ` + ManualContents + `900 large{"series":"Hand"} large 0`; kept != want {
		t.Fatalf("got %s, want %s", kept, want)
	}

	exec(`DELETE FROM comic_universe_memberships`)

	if got := list(); got != "[german0false large0true six0false]" {
		t.Fatalf("after deletion: %s", got)
	}
}
