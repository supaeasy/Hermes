package organize

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"hermes/internal/database"
	"hermes/internal/metadata"
	"hermes/internal/scanner"
)

func TestTarget(t *testing.T) {
	year, start := 2013, 2012
	original := database.ComicReference{Series: "JLA", Publisher: "DC", StartYear: &[]int{1997}[0]}

	for want, c := range map[string]database.OrganizeCandidate{
		"Library/Panini Deutschland/Flash (2012)/Flash #005 (2013).cbr": {
			Series: "Flash", Number: "5", Publisher: "Panini Deutschland",
			StartYear: &start, Year: &year, BookRecord: database.BookRecord{Format: "CBR"},
		},
		"Library/DC/Superman - The Kryptonite Spectrum/Superman - The Kryptonite Spectrum #007.1.cbz": {
			Series: "Superman: The Kryptonite Spectrum", Number: "7.1", Publisher: "DC",
			BookRecord: database.BookRecord{Format: "cbz"},
		},
		"Library/Ohne Verlag/Lobo vs. Superman (2012)/Lobo vs. Superman (2013).cbz": {
			Series: "Lobo vs. Superman", StartYear: &start, Year: &year,
			BookRecord: database.BookRecord{Format: "cbz"},
		},
		"Library/DC/JLA (1997)/JLA #11-15.cbz": {
			Title: "JLA #11-15", Original: &original, Year: &year,
			BookRecord: database.BookRecord{Format: "cbz"},
		},
		"Library/Ohne Verlag/Fan Tales/The Origin.cbz": {
			Series: "Fan Tales", Title: "The Origin", Own: true,
			BookRecord: database.BookRecord{Format: "cbz"},
		},
		"Library/DC/AC-DC/AC-DC #100.pdf": {
			Series: "../AC/DC", Number: "100", Publisher: "DC",
			BookRecord: database.BookRecord{Format: "pdf"},
		},
	} {
		if got, ok := Target(c); !ok || got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}

	if _, ok := Target(database.OrganizeCandidate{Title: "Unknown"}); ok {
		t.Error("unidentified comic sorted")
	}
}

// A sorted comic keeps everything known about it, and no other file is
// ever replaced.
func TestOrganize(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	add := func(relative string) database.OrganizeCandidate {
		t.Helper()

		file := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(file, []byte("comic"), 0o644); err != nil {
			t.Fatal(err)
		}

		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}

		c := database.OrganizeCandidate{
			BookRecord: database.BookRecord{
				ID: scanner.BookID("default", relative), Path: file, RelativePath: relative,
				Format: "cbr", Size: info.Size(), Modified: info.ModTime().UnixNano(),
			},
			Series: "Flash", Number: "5", Publisher: "Panini",
		}

		if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES (?, 'Flash 05', ?, ?, 'cbr', ?, ?, 'default')`,
			c.ID, c.Path, c.RelativePath, c.Size, c.Modified); err != nil {
			t.Fatal(err)
		}

		return c
	}

	first := add("Flash 05 (Panini)/Flash 05.cbr")

	if _, err := db.Exec(`
INSERT INTO users (id, username, password_hash, role) VALUES ('u', 'u', 'x', 'admin');
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed) VALUES ('u', ?, 7, 0);
INSERT INTO cover_matches (book_id, modified, size, version, issue_id, series, number, publisher, language, distance)
VALUES (?, ?, ?, 'x', 5, 'Flash', '5', 'Panini', 'de', 3);
INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status) VALUES (?, ?, ?, 4, 'completed');
INSERT INTO series (id, library_id, name) VALUES ('flash', 'default', 'Flash');
INSERT INTO series_books (book_id, series_id, source_modified, source_size) VALUES (?, 'flash', ?, ?);
`, first.ID, first.ID, first.Modified, first.Size, first.ID, first.Modified, first.Size,
		first.ID, first.Modified, first.Size); err != nil {
		t.Fatal(err)
	}

	if err := organize(ctx, db, "default", root, first); err != nil {
		t.Fatal(err)
	}

	target := "Library/Panini/Flash/Flash #005.cbr"
	newID := scanner.BookID("default", target)

	var page int
	var path, status string
	if err := db.QueryRow(`
SELECT p.current_page, b.relative_path, j.status
FROM user_reading_progress p
JOIN books b ON b.id = p.book_id
JOIN cover_matches c ON c.book_id = b.id
JOIN metadata_jobs j ON j.book_id = b.id
JOIN series_books s ON s.book_id = b.id
WHERE b.id = ?`, newID).Scan(&page, &path, &status); err != nil || page != 7 || path != target || status != "pending" {
		t.Fatalf("book not moved: %d %q %q %v", page, path, status, err)
	}

	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(root, scanner.ProcessedFolder)); !os.IsNotExist(err) {
		t.Fatalf("original kept: %v", err)
	}

	if _, err := os.Stat(filepath.Join(root, "Flash 05 (Panini)")); !os.IsNotExist(err) {
		t.Fatalf("empty inbox folder kept: %v", err)
	}

	books, err := scanner.Scan(root)
	if err != nil || len(books) != 1 || books[0].RelativePath != target {
		t.Fatalf("scan sees %+v, %v", books, err)
	}

	// An accepted copy is listed as well.
	if err := organize(ctx, db, "default", root, add("Flash 05 copy.cbr")); err != nil {
		t.Fatal(err)
	}

	var available int
	if err := db.QueryRow(`SELECT available FROM books WHERE relative_path = 'Library/Panini/Flash/Flash #005 (2).cbr'`).Scan(&available); err != nil || available != 1 {
		t.Fatalf("copy not listed: %d, %v", available, err)
	}

	// A different comic of the same name gets a number as well.
	third := add("Flash 05 other.cbr")
	if err := os.WriteFile(third.Path, []byte("other comic"), 0o644); err != nil {
		t.Fatal(err)
	}

	info, _ := os.Stat(third.Path)
	third.Size, third.Modified = info.Size(), info.ModTime().UnixNano()

	if _, err := db.Exec(`UPDATE books SET size = ?, modified = ? WHERE id = ?`, third.Size, third.Modified, third.ID); err != nil {
		t.Fatal(err)
	}

	if err := organize(ctx, db, "default", root, third); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(filepath.Join(root, "Library", "Panini", "Flash", "Flash #005 (3).cbr")); err != nil {
		t.Fatal(err)
	}

	// A comic added again after its file was deleted is listed at once,
	// whether Hermes noticed the deletion or not.
	for available, relative := range []string{"again.cbr", "and again.cbr"} {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(target))); err != nil {
			t.Fatal(err)
		}

		if _, err := db.Exec(`UPDATE books SET available = ? WHERE id = ?`, available, newID); err != nil {
			t.Fatal(err)
		}

		again := add(relative)

		if err := organize(ctx, db, "default", root, again); err != nil {
			t.Fatal(err)
		}

		var modified int64
		if err := db.QueryRow(`
SELECT p.current_page, b.modified
FROM books b JOIN user_reading_progress p ON p.book_id = b.id AND p.user_id = 'u'
WHERE b.id = ? AND b.available = 1`, newID).Scan(&page, &modified); err != nil || page != 7 || modified != again.Modified {
			t.Fatalf("%s not listed: page %d, modified %d, %v", relative, page, modified, err)
		}

		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(target))); err != nil {
			t.Fatal(err)
		}
	}
}

// Once the cause of a failure is gone, a comic is sorted without a restart.
func TestSortAgainAfterFailure(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()

	db, err := database.Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	file := filepath.Join(root, "Flash 05.cbr")
	blocked := filepath.Join(root, "Library")

	for _, name := range []string{file, blocked} {
		if err := os.WriteFile(name, []byte("comic"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}

	size, modified := info.Size(), info.ModTime().UnixNano()

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, library_id)
VALUES ('b', 'Flash 05', ?, 'Flash 05.cbr', 'cbr', ?, ?, 'default');
INSERT INTO book_metadata (book_id, source_modified, source_size) VALUES ('b', ?, ?);
INSERT INTO metadata_jobs (book_id, modified, size, parser_version, status) VALUES ('b', ?, ?, ?, 'completed');
INSERT INTO book_metadata_overrides (book_id, series, number, publisher) VALUES ('b', 'Flash', '5', 'Panini');
`, file, size, modified, modified, size, modified, size, metadata.ParserVersion); err != nil {
		t.Fatal(err)
	}

	library := database.Library{ID: "default", RootPath: root, Type: "comics"}
	problems := make(map[string]string)

	if !sortReady(ctx, db, library, map[string]bool{"b": true}, problems) || len(problems) != 1 {
		handled, err := next(ctx, db, library, "", func(c database.OrganizeCandidate) bool { t.Logf("%+v", c); return true })
		var dump string
		dumpErr := db.QueryRow(`SELECT json_array(b.id, b.available, b.library_id, b.size, b.modified, m.source_size, m.source_modified, j.status, j.parser_version, j.size, j.modified, o.series)
FROM books b LEFT JOIN book_metadata m ON m.book_id = b.id LEFT JOIN metadata_jobs j ON j.book_id = b.id LEFT JOIN book_metadata_overrides o ON o.book_id = b.id`).Scan(&dump)
		t.Fatalf("problems: %v %q %v %s %v", problems, handled, err, dump, dumpErr)
	}

	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}

	if !sortReady(ctx, db, library, map[string]bool{"b": true}, problems) || len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}

	if _, err := os.Stat(filepath.Join(root, "Library", "Panini", "Flash", "Flash #005.cbr")); err != nil {
		t.Fatal(err)
	}
}

func TestUnsettled(t *testing.T) {
	year := 2012
	c := database.OrganizeCandidate{
		Series: "Flash", Number: "5", Publisher: "Panini", StartYear: &year, Year: &year,
		BookRecord: database.BookRecord{Format: "cbr"},
	}

	for path, want := range map[string]bool{
		"Flash 05.cbr":                                          true,
		"Library/Panini/Flash (2012)/Flash #005 (2012).cbr":     false,
		"Library/Panini/Flash (2012)/Flash #005 (2012) (2).cbr": false,
		"Library/DC Comics/Flash/Flash #005 (2012).cbr":         true,
	} {
		c.RelativePath = path
		if unsettled(c) != want {
			t.Errorf("%s: want %v", path, want)
		}
	}
}
