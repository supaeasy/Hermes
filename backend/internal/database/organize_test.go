package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestNormalizeIssueNumber(t *testing.T) {
	for number, want := range map[string]string{
		"005": "5", "5": "5", "[5]": "5", "0": "0", "000": "0",
		"0.5": "0.5", "007.1": "7.1", "12A": "12a", "[nn]": "nn", "": "",
	} {
		if got := NormalizeIssueNumber(number); got != want {
			t.Errorf("%q: got %q, want %q", number, got, want)
		}
	}
}

// Candidates come in path order from a given point, without the
// processed folder.
func TestNextOrganizeCandidate(t *testing.T) {
	ctx := context.Background()

	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`INSERT INTO series (id, library_id, name) VALUES ('s', 'default', 'Flash')`); err != nil {
		t.Fatal(err)
	}

	for _, relative := range []string{"b.cbr", "a.cbr", "processed/c.cbr", "d.cbr"} {
		if _, err := db.Exec(`INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES (?, ?, ?, ?, 'cbr', 1, 1, 'default')`, relative, relative, "/"+relative, relative); err != nil {
			t.Fatal(err)
		}

		for _, statement := range []string{
			`INSERT INTO book_metadata (book_id, source_modified, source_size) VALUES (?, 1, 1)`,
			`INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status) VALUES (?, 1, 1, 5, 'completed')`,
			`INSERT INTO series_books (book_id, series_id, source_modified, source_size) VALUES (?, 's', 1, 1)`,
			`INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
VALUES (?, 1, 1, 'x', 5, 'Flash', '5', 'DC', 'en', 0)`,
		} {
			if _, err := db.Exec(statement, relative); err != nil {
				t.Fatal(err)
			}
		}
	}

	all := func(OrganizeCandidate) bool { return true }
	var got []string

	for after := ""; ; {
		c, err := NextOrganizeCandidate(ctx, db, "default", 5, after, all)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}

		got = append(got, c.RelativePath)
		after = c.RelativePath
	}

	if want := "[a.cbr b.cbr d.cbr]"; fmt.Sprint(got) != want {
		t.Fatalf("got %v, want %s", got, want)
	}
}
