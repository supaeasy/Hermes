package database

import (
	"context"
	"path/filepath"
	"testing"
)

// A new reading of the pages replaces an earlier, different one, but
// never contents from another source.
func TestForgetCollectedEdition(t *testing.T) {
	ctx := context.Background()

	db, err := Open(filepath.Join(t.TempDir(), "hermes.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if _, err := db.Exec(`
INSERT INTO books (id, title, path, relative_path, format, size, modified, page_count, library_id)
VALUES ('flash', 'Flash 3', '/Flash 3.cbr', 'Flash 3.cbr', 'cbr', 5, 7, 52, 'default')`); err != nil {
		t.Fatal(err)
	}

	issue := func(series, number string, start int) CollectedIssue {
		return CollectedIssue{Comic: ComicReference{
			Series: series, Number: number, NumberKind: "issue", Publisher: "DC", StartYear: &start,
		}}
	}

	save := func(source string, issues ...CollectedIssue) {
		t.Helper()

		if _, err := db.Exec(`DELETE FROM collected_editions`); err != nil {
			t.Fatal(err)
		}

		if err := SaveCollectedEditionIfAbsent(db, CollectedEdition{
			BookID: "flash", Source: source, Reference: "file:Flash 3.cbr",
			SourceModified: 7, SourceSize: 5, Issues: issues,
		}); err != nil {
			t.Fatal(err)
		}
	}

	stored := func() int {
		t.Helper()

		var count int
		if err := db.QueryRow(`SELECT count(*) FROM collected_edition_issues WHERE book_id = 'flash'`).Scan(&count); err != nil {
			t.Fatal(err)
		}

		return count
	}

	jla := issue("JLA", "37", 1997)
	flash := []CollectedIssue{issue("The Flash", "151", 1987), issue("The Flash", "152", 1987)}

	save("Printed contents page", jla)

	// The same reading stays.
	if forgotten, err := ForgetCollectedEdition(ctx, db, "flash", "Printed contents page", []CollectedIssue{jla}); err != nil || forgotten || stored() != 1 {
		t.Fatalf("same reading removed: %v, %v", forgotten, err)
	}

	// A different reading, or none, replaces it.
	for _, current := range [][]CollectedIssue{flash, nil} {
		save("Printed contents page", jla)

		if forgotten, err := ForgetCollectedEdition(ctx, db, "flash", "Printed contents page", current); err != nil || !forgotten || stored() != 0 {
			t.Fatalf("wrong reading kept for %v: %v, %v", current, forgotten, err)
		}
	}

	// Pages set by hand must not get lost.
	save("Printed contents page", jla)

	if _, err := db.Exec(`
INSERT INTO collected_issue_locations (book_id, position, page_start, evidence, source_modified, source_size)
VALUES ('flash', 1, 4, 'manual', 7, 5)`); err != nil {
		t.Fatal(err)
	}

	if forgotten, err := ForgetCollectedEdition(ctx, db, "flash", "Printed contents page", flash); err != nil || forgotten || stored() != 1 {
		t.Fatalf("pages set by hand removed: %v, %v", forgotten, err)
	}

	// Contents from the catalog or entered by hand stay.
	save("Grand Comics Database 2026-12-15", jla)

	if forgotten, err := ForgetCollectedEdition(ctx, db, "flash", "Printed contents page", flash); err != nil || forgotten || stored() != 1 {
		t.Fatalf("catalog contents removed: %v, %v", forgotten, err)
	}
}
