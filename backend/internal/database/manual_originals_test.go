package database

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

// Translations without originals are listed until they have some or an
// administrator finds that there are none.
func TestOpenOriginals(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()

	for _, book := range []struct {
		id, language, reason string
		issue                int
	}{{"english", "en", "", 1}, {"german", "de", "", 2}, {"range", "", "range", 0}, {"unknown", "", "cover", 0}} {
		if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES (?1, ?1, ?1, ?1, 'cbr', 5, 7, 50, 'default')`, book.id); err != nil {
			t.Fatal(err)
		}

		if err := SaveCoverMatch(ctx, db, CoverMatch{
			BookID: book.id, Modified: 7, Size: 5, Version: "v", IssueID: int64(book.issue),
			Series: "Flash", Number: fmt.Sprint(book.issue), Language: book.language, Reason: book.reason,
		}); err != nil {
			t.Fatal(err)
		}
	}

	check := func(want string) {
		t.Helper()

		open, err := ListBooks(db, "", "", 100, 0, "", "", "", "open")
		if err != nil || open.Total != open.OpenOriginals {
			t.Fatalf("open: %+v, %v", open, err)
		}

		var got string
		for _, book := range open.Books {
			got += book.ID + " " + book.Originals + " "
		}

		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}

		all, err := ListBooks(db, "", "", 100, 0)
		if err != nil || all.Total != 4 || all.OpenOriginals != open.Total {
			t.Fatalf("all: %+v, %v", all, err)
		}
	}

	check("german pending range pending ")

	step := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	step(SetContentsVersion(ctx, db, "german", "1"))
	check("german missing range pending ")

	for _, id := range []string{"german", "range"} {
		if marked, err := SetNoOriginals(ctx, db, id); err != nil || !marked {
			t.Fatalf("%s: %t, %v", id, marked, err)
		}
	}
	check("")

	// Neither a search that was still running nor a new catalog undoes it.
	step(SetContentsVersion(ctx, db, "german", "1"))
	step(SaveCoverMatch(ctx, db, CoverMatch{BookID: "range", Modified: 7, Size: 5, Version: "w", Reason: "range"}))
	check("")

	if book, _, err := NextBookForContents(ctx, db, "2"); err == nil {
		t.Fatalf("searched again: %+v", book)
	}

	step(RestoreAutomaticContents(ctx, db, "range"))
	check("range pending ")

	// Issues entered later replace the mark.
	year := 1987
	step(SaveCollectedEdition(db, CollectedEdition{
		BookID: "german", Source: ManualContents, Reference: "test", SourceModified: 7, SourceSize: 5,
		Issues: []CollectedIssue{{Comic: ComicReference{Series: "Flash", Number: "1", NumberKind: "issue", StartYear: &year}}},
	}))

	if none, err := HasNoOriginals(ctx, db, "german"); err != nil || none {
		t.Fatalf("mark kept: %t, %v", none, err)
	}

	if marked, err := SetNoOriginals(ctx, db, "german"); err != nil || marked {
		t.Fatalf("marked with originals: %t, %v", marked, err)
	}

	step(RestoreAutomaticContents(ctx, db, "german"))
	check("german pending range pending ")
}
