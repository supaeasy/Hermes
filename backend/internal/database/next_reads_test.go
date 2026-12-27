package database

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFollowingBook(t *testing.T) {
	open := func(ids ...string) []BookRecord {
		var books []BookRecord
		for _, id := range ids {
			books = append(books, BookRecord{ID: id})
		}
		return books
	}
	read := func(id string) []BookRecord { return []BookRecord{{ID: id, Completed: true}} }

	for name, test := range map[string]struct {
		steps   [][]BookRecord
		current string
		want    string
	}{
		"next":                     {[][]BookRecord{open("a"), open("b"), open("c")}, "a", "b"},
		"last":                     {[][]BookRecord{open("a"), open("b")}, "b", ""},
		"not in the list":          {[][]BookRecord{open("a")}, "x", ""},
		"not owned":                {[][]BookRecord{open("a"), nil, open("c")}, "a", "c"},
		"already read":             {[][]BookRecord{open("a"), read("b"), open("c")}, "a", "c"},
		"everything read":          {[][]BookRecord{read("a"), read("b"), read("c")}, "a", "b"},
		"collection of neighbours": {[][]BookRecord{open("a"), open("a"), open("b")}, "a", "b"},
		"between two of its own":   {[][]BookRecord{open("a"), open("b"), open("a"), open("c")}, "a", "b"},
		"back after the insertion": {[][]BookRecord{read("a"), open("b"), read("a"), open("c")}, "b", "c"},
		"read with an insertion":   {[][]BookRecord{read("a"), read("b"), read("a"), read("c")}, "a", "c"},
	} {
		got, ok := followingBook(test.steps, open(test.current))
		if got.ID != test.want || ok != (test.want != "") {
			t.Errorf("%s: got %q %v, want %q", name, got.ID, ok, test.want)
		}
	}
}

// The next comics follow the numbers of the series and the order of the
// arc, also for the version of an issue that lists do not show.
func TestNextReads(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()

	if err := SaveMetronArc(ctx, db, "Terminus", []ArcIssue{
		{"Flash", 1987, "2"}, {"Impulse", 1995, "10"}, {"Flash", 1987, "10"},
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`
INSERT INTO series (id, library_id, name, start_year) VALUES
    ('flash', 'default', 'Flash', 1987), ('impulse', 'default', 'Impulse', 1995)`); err != nil {
		t.Fatal(err)
	}

	for _, book := range []struct {
		id, series, name, number, arc string
		size                          int
	}{
		{"flash-2", "flash", "Flash", "2", "", 900},
		{"flash-2-small", "flash", "Flash", "2", "", 100},
		{"flash-10", "flash", "Flash", "10", "", 5},
		{"flash-11", "flash", "Flash", "11", "Loose", 5},
		{"flash-9", "flash", "Flash", "9", "Loose", 5},
		{"impulse-10", "impulse", "Impulse", "10", "", 5},
	} {
		for _, query := range []struct {
			text string
			args []any
		}{
			{`INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?1, ?1, ?1, ?1, 'cbz', ?2, 7, 50, 'default')`, []any{book.id, book.size}},
			{`INSERT INTO series_books (series_id, book_id, source_modified, source_size) VALUES (?, ?, 7, ?)`,
				[]any{book.series, book.id, book.size}},
			{`INSERT INTO book_metadata (book_id, series, number, language, story_arc, source, source_modified, source_size)
VALUES (?, ?, ?, 'en', ?, 'filename', 7, ?)`, []any{book.id, book.name, book.number, book.arc, book.size}},
			{`INSERT INTO book_series_context (book_id, number_kind, source_modified, source_size) VALUES (?, 'issue', 7, ?)`,
				[]any{book.id, book.size}},
		} {
			if _, err := db.Exec(query.text, query.args...); err != nil {
				t.Fatalf("%s: %v", query.text, err)
			}
		}
	}

	for id, want := range map[string]string{
		"flash-2":       "Terminus: impulse-10 / Flash: flash-9",
		"flash-2-small": "Terminus: impulse-10 / Flash: flash-9",
		"flash-9":       "Loose: flash-11 / Flash: flash-10",
		"flash-10":      " / Flash: flash-11",
		"flash-11":      "",
		"impulse-10":    "Terminus: flash-10",
	} {
		next, err := NextReadsForUser(ctx, "", db, id)
		if err != nil {
			t.Fatal(err)
		}

		got := ""
		for _, arc := range next.Arcs {
			got += arc.Name + ": " + arc.Book.ID
		}
		if next.Series != nil {
			got += " / " + next.Series.Name + ": " + next.Series.Book.ID
		}

		if got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}

	if _, err := db.Exec(`
INSERT INTO comic_universes (id, name, kind) VALUES ('test', 'Test', 'franchise');
INSERT INTO universe_continuities (id, universe_id, name) VALUES ('main', 'test', 'Main');
INSERT INTO chronology_sources (id, name, source_kind) VALUES ('list', 'List', 'curated');
INSERT INTO chronology_placements
    (id, continuity_id, source_id, book_id, title, series_name, series_start_year, issue_number, relative_order, source_item_key)
VALUES
    ('p1', 'main', 'list', 'flash-11', 'Flash #11', 'Flash', 1987, '11', 3, 'k1'),
    ('p2', 'main', 'list', 'flash-2-small', 'Flash #2', 'Flash', 1987, '2', 1, 'k2'),
    ('p3', 'main', 'list', NULL, 'Flash #3', 'Flash', 1987, '3', 2, 'k3');
INSERT INTO chronology_match_results (placement_id, status)
VALUES ('p1', 'matched'), ('p2', 'matched'), ('p3', 'missing')`); err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct {
		book           string
		page, done, at int
		want           string
	}{
		{"flash-2", 50, 1, 10, "arc Terminus: impulse-10, timeline Main: flash-11, series Flash: flash-9, "},
		// A comic being read is not a recommendation.
		{"impulse-10", 3, 0, 20, "timeline Main: flash-11, series Flash: flash-9, "},
		{"impulse-10", 50, 1, 30, "arc Terminus: flash-10, timeline Main: flash-11, series Flash: flash-9, "},
		// One comic is offered once, for the comic finished last.
		{"flash-9", 50, 1, 40, "arc Loose: flash-11, series Flash: flash-10, "},
	} {
		if _, err := db.Exec(`
INSERT OR REPLACE INTO reading_progress (book_id, current_page, completed, updated_at) VALUES (?, ?, ?, ?)`,
			step.book, step.page, step.done, step.at); err != nil {
			t.Fatal(err)
		}

		found, err := RecommendationsForUser(ctx, "", db)
		if err != nil {
			t.Fatal(err)
		}

		got := ""
		for _, next := range found {
			got += next.Kind + " " + next.Name + ": " + next.Book.ID + ", "
		}

		if got != step.want {
			t.Errorf("%s at %d: got %q, want %q", step.book, step.at, got, step.want)
		}
	}
}
