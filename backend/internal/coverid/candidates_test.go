package coverid

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"hermes/internal/database"
	"hermes/internal/thumbnail"
)

// An administrator finds an issue recognition missed and assigns it.
func TestChoicesAndAssign(t *testing.T) {
	t.Setenv("HERMES_CACHE_DIR", t.TempDir())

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

	for _, test := range []struct {
		name, search string
		want         int64
	}{
		{"Wonder Woman v01 - Blood (2012) (digital-Empire).cbr", "", 1611},
		{"Wonder Woman - Blood.cbr", "", 1611},
		{"Action Comics 0231 (2013) (digital-Empire).cbr", "", 1641},
		{"Unknown.cbr", "action comics 23.1", 1641},
		{"Unknown.cbr", "Action Comics 1957 231", 1631},
		{"Unknown.cbr", "Batman/Superman Worlds Finest 2", 1602},
		{"Hitman 1-2 (1996).cbz", "Hitman 1996 #2", 912},
		{"Unknown.cbr", "", 0},
	} {
		choices, err := worker.Choices(ctx, database.BookRecord{RelativePath: "New/" + test.name}, test.search)
		if err != nil {
			t.Fatal(err)
		}

		var got int64
		if len(choices) > 0 {
			got = choices[0].IssueID
		}

		if got != test.want {
			t.Errorf("%s, %q: got %+v, want %d", test.name, test.search, choices, test.want)
		}
	}

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('lobo', 'x', '/c/x.cbr', 'x.cbr', 'cbr', 5, 7, 'default');
INSERT INTO book_metadata (book_id, title, source, source_modified, source_size)
VALUES ('lobo', 'x', 'filename', 7, 5);
INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status)
VALUES ('lobo', 7, 5, 2, 'completed');
`); err != nil {
		t.Fatal(err)
	}

	book := database.BookRecord{ID: "lobo", RelativePath: "x.cbr", Modified: 7, Size: 5}

	if err := worker.Assign(ctx, book, 999999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unknown issue: %v", err)
	}

	assigned := func(want int64) {
		t.Helper()

		match, err := database.GetCoverMatch(db, book)
		if err != nil || match.IssueID != want || match.Reason != database.ManualMatch {
			t.Fatalf("got %+v, %v, want issue %d", match, err, want)
		}
	}

	if err := worker.Assign(ctx, book, 200); err != nil {
		t.Fatal(err)
	}
	assigned(200)

	var status string
	if err := db.QueryRow(`SELECT status FROM metadata_jobs`).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("metadata job not reopened: %q, %v", status, err)
	}

	// A check that was still running must not undo the choice.
	if err := database.SaveCoverMatch(ctx, db, database.CoverMatch{
		BookID: "lobo", Modified: 7, Size: 5, Version: worker.version, Reason: reasonCover,
	}); err != nil {
		t.Fatal(err)
	}
	assigned(200)

	// Original issues of a wrong match go, those entered by hand stay.
	for source, want := range map[string]int{"Grand Comics Database": 0, database.ManualContents: 1} {
		if _, err := db.Exec(`
INSERT OR REPLACE INTO collected_editions (book_id, source, reference, source_modified, source_size)
VALUES ('lobo', ?, 'test', 7, 5)`, source); err != nil {
			t.Fatal(err)
		}

		for _, issue := range []int64{100, 200} {
			if err := worker.Assign(ctx, book, issue); err != nil {
				t.Fatal(err)
			}
			assigned(issue)
		}

		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM collected_editions`).Scan(&count); err != nil || count != want {
			t.Fatalf("%s: %d collections, %v", source, count, err)
		}
	}

	// Covers are compared only after they were loaded.
	if _, err := Similarity(book, 200); !errors.Is(err, ErrNotCached) {
		t.Fatalf("cover not loaded: %v", err)
	}

	directory, published := catalogCoverName(200)
	local := thumbnail.CoverPath("lobo", 7, 5)

	for path, seed := range map[string]int64{published + ".jpg": 1, filepath.Join(directory, "100.jpg"): 2, local: 1} {
		var data bytes.Buffer
		if err := jpeg.Encode(&data, artwork(seed), nil); err != nil {
			t.Fatal(err)
		}

		os.MkdirAll(filepath.Dir(path), 0o755)

		if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for issue, want := range map[int64]string{200: "same", 100: "different"} {
		if got, err := Similarity(book, issue); err != nil || got != want {
			t.Errorf("issue %d: %q, %v", issue, got, err)
		}
	}
}
