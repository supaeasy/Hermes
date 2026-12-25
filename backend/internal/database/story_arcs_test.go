package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// An arc shows its whole list with the comics that hold its issues,
// whether they are single issues, translations or collections.
func TestStoryArcs(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()

	if err := SaveMetronArc(ctx, db, "The Final Night", []ArcIssue{
		{"The Final Night", 1996, "1"}, {"Superman", 1987, "117"}, {"The Flash", 1987, "1,000"},
	}); err != nil {
		t.Fatal(err)
	}

	add := func(id, series string, start int, number, language, arc string, originals ...string) {
		t.Helper()

		for _, query := range []struct {
			text string
			args []any
		}{
			{`INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?1, ?1, ?1, ?1, 'cbz', 5, 7, 50, 'default')`, []any{id}},
			{`INSERT INTO series (id, library_id, name, start_year) VALUES (?1, 'default', ?2, ?3)`,
				[]any{"s-" + id, series, start}},
			{`INSERT INTO series_books (series_id, book_id, source_modified, source_size) VALUES ('s-' || ?1, ?1, 7, 5)`,
				[]any{id}},
			{`INSERT INTO book_metadata (book_id, series, number, language, story_arc, source, source_modified, source_size)
VALUES (?, ?, ?, ?, ?, 'filename', 7, 5)`, []any{id, series, number, language, arc}},
			{`INSERT INTO book_series_context (book_id, number_kind, source_modified, source_size) VALUES (?, 'issue', 7, 5)`,
				[]any{id}},
		} {
			if _, err := db.Exec(query.text, query.args...); err != nil {
				t.Fatalf("%s: %v", query.text, err)
			}
		}

		if len(originals) == 0 {
			return
		}

		var issues []CollectedIssue
		year := 1987
		for _, number := range originals {
			issues = append(issues, CollectedIssue{Comic: ComicReference{
				Series: "Superman", Number: number, NumberKind: "issue", Publisher: "DC", StartYear: &year,
			}})
		}

		if err := SaveCollectedEdition(db, CollectedEdition{
			BookID: id, Source: "test", Reference: "test", SourceModified: 7, SourceSize: 5, Issues: issues,
		}); err != nil {
			t.Fatal(err)
		}
	}

	add("a-collection", "Superman", 1999, "1", "de", "", "116", "117", "118")
	add("b-german", "Superman", 1996, "9", "de", "Final Night, Other Spelling", "117")
	add("c-german-same-year", "Superman", 1987, "117", "de", "")
	add("d-flash", "Flash", 1987, "1000", "en", "")
	add("e-special", "Night Special", 1996, "1", "en", "Final Night")
	add("f-own", "Hitman", 1996, "1", "en", "Own Arc, Second")

	badges, err := loadBookBadges(db, "")
	if err != nil {
		t.Fatal(err)
	}

	for id, want := range map[string]string{
		"a-collection": "The Final Night", "b-german": "The Final Night", "c-german-same-year": "",
		"d-flash": "The Final Night", "e-special": "The Final Night", "f-own": "Own Arc|Second",
	} {
		book := BookRecord{ID: id}
		badges.add(&book)

		if got := strings.Join(book.StoryArcs, "|"); got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}

	check := func(name, want string) {
		t.Helper()

		arc, err := GetStoryArcForUser(ctx, "", db, name)
		if err != nil {
			t.Fatal(err)
		}

		got := fmt.Sprint(arc.Name, " ", arc.Listed)
		for _, issue := range arc.Issues {
			got += fmt.Sprintf(" / %s %s:", issue.Series, issue.Number)
			for _, book := range issue.Books {
				got += " " + book.ID
			}
		}

		if got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	}

	check("final night", "The Final Night true / The Final Night 1: / Superman 117: b-german a-collection"+
		" / The Flash 1,000: d-flash /  : e-special")
	check("Own Arc", "Own Arc false /  : f-own")

	if _, err := GetStoryArcForUser(ctx, "", db, "Nothing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unknown arc: %v", err)
	}

	// What was entered by hand wins.
	if _, err := db.Exec(`INSERT INTO book_metadata_overrides (book_id, story_arc) VALUES ('d-flash', '')`); err != nil {
		t.Fatal(err)
	}

	if arcs, err := loadStoryArcs(db); err != nil || len(arcs.books["d-flash"]) != 0 {
		t.Fatalf("got %v, %v", arcs.books["d-flash"], err)
	}
}
