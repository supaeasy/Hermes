package coverid

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// Guesses continue the comics next to a translation and look for series
// with its title. A star marks what is suggested.
func TestOriginalCandidates(t *testing.T) {
	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	worker, err := New(db, testCatalog(t), "", "")
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()

	// One comic for each number of a German series that began in 1999.
	fill := func(series string, contents map[int]string) {
		t.Helper()

		if _, err := db.Exec(`DELETE FROM books`); err != nil {
			t.Fatal(err)
		}

		for number := 1; number <= 9; number++ {
			id := fmt.Sprint("b", number)

			if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?1, ?1, ?1, ?1, 'cbr', 5, 7, 50, 'default')`, id); err != nil {
				t.Fatal(err)
			}

			if _, err := db.Exec(`
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, start_year, distance)
VALUES (?, 7, 5, 'v', ?, ?, ?, 'Dino', 'de', 1999, 0)`, id, number, series, fmt.Sprint(number)); err != nil {
				t.Fatal(err)
			}

			if contents[number] == "" {
				continue
			}

			issues, err := worker.provider.NamedIssues(ctx, contents[number], nil)
			if err != nil {
				t.Fatal(err)
			}

			if err := database.SaveCollectedEdition(db, database.CollectedEdition{
				BookID: id, Source: "test", Reference: "test", SourceModified: 7, SourceSize: 5, Issues: issues,
			}); err != nil {
				t.Fatal(err)
			}
		}
	}

	check := func(number int, search, want string) {
		t.Helper()

		book := database.BookRecord{ID: fmt.Sprint("b", number), RelativePath: "x.cbr", Modified: 7, Size: 5}
		issues, err := worker.OriginalCandidates(ctx, book, search)

		var got []string
		for _, issue := range issues {
			text := issue.Name + " " + issue.Basis + issue.Neighbour
			if issue.Suggested {
				text += "*"
			}
			got = append(got, strings.TrimSpace(text))
		}

		result := strings.Join(got, ", ")
		if err != nil {
			result = err.Error()
		}

		if result != want {
			t.Errorf("%d %q: got %q, want %q", number, search, result, want)
		}
	}

	fill("Dino präsentiert: Hitman", map[int]string{1: "Hitman (1996) #1\nBatman Beyond (1999) #1"})
	check(2, "", "Hitman (1996) #2 follows1*, Batman Beyond (1999) #2 follows1*, Hitman (1960) #2 title")
	check(3, "", "Batman Beyond (1999) #3 estimate1")

	// Only the original series knows a number, or the next comic.
	fill("Hitman", map[int]string{2: "Batman Beyond (1999) #3"})
	check(1, "", "Batman Beyond (1999) #2 precedes2*, Hitman (1996) #1 title, Hitman (1996) #2 double, Hitman (1960) #1 title")

	// A series that paused may go on.
	fill("Unknown", map[int]string{1: "The Flash (1987) #151", 2: "JLA #37"})
	check(3, "", "The Flash (1987) #152 follows1")

	for search, want := range map[string]string{
		"Batman Beyond (1999) 2-3": "Batman Beyond (1999) #2*, Batman Beyond (1999) #3*",
		"Batman Beyond #1":         "Batman Beyond (1999) #1*",
		"The Flash 151":            "The Flash (1987) #151, The Flash (1959) #151",
		"Hitman 1-2":               `Several series fit "Hitman #1-2". Add the start year: 1960, 1996`,
		"Nobody 7":                 `The catalog has no series for "Nobody #7"`,
	} {
		check(1, search, want)
	}

	// The German edition is not an original.
	issues, err := worker.provider.CatalogOriginals(ctx, []int64{200, 100, 101, 999999})
	if err != nil || len(issues) != 1 || issues[0].IssueID != 100 || issues[0].Name != offline.NameIssue(issues[0].Comic) {
		t.Fatalf("got %+v, %v", issues, err)
	}
}
