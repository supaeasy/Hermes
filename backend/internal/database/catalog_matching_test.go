package database

import "testing"

// TestCatalogMatchingExact verifies a source reference
// matches only a compatible series run and publication year.
func TestCatalogMatchingExact(t *testing.T) {
	year := 2020

	reference := ComicReference{
		Series:          "Example",
		Number:          "1",
		NumberKind:      "unknown",
		StartYear:       &year,
		PublicationYear: &year,
	}

	candidate := ComicMatchCandidate{
		BookID:          "local-book",
		Series:          "Example",
		Number:          "1",
		NumberKind:      "issue",
		StartYear:       &year,
		PublicationYear: &year,
	}

	result, evidence := catalogMatchReference(
		reference,
		[]ComicMatchCandidate{candidate},
	)

	if result.Status != "matched" ||
		result.BookID != "local-book" ||
		evidence == "" {
		t.Fatalf("Unexpected match: %+v", result)
	}
}

// TestCatalogMatchingWrongRun rejects similar issue
// numbers from different series runs.
func TestCatalogMatchingWrongRun(t *testing.T) {
	first, second := 2011, 2016

	reference := ComicReference{
		Series:          "Example",
		Number:          "1",
		NumberKind:      "unknown",
		StartYear:       &first,
		PublicationYear: &first,
	}

	candidate := ComicMatchCandidate{
		BookID:          "wrong-run",
		Series:          "Example",
		Number:          "1",
		NumberKind:      "issue",
		StartYear:       &second,
		PublicationYear: &second,
	}

	result, _ := catalogMatchReference(
		reference,
		[]ComicMatchCandidate{candidate},
	)

	if result.Status == "matched" {
		t.Fatal("Incorrect series run matched")
	}
}

// TestCatalogMatchingAmbiguous verifies multiple compatible
// archives cannot silently resolve to one arbitrary book.
func TestCatalogMatchingAmbiguous(t *testing.T) {
	year := 2020

	reference := ComicReference{
		Series:          "Example",
		Number:          "1",
		NumberKind:      "unknown",
		StartYear:       &year,
		PublicationYear: &year,
	}

	first := ComicMatchCandidate{
		BookID:          "first",
		Series:          "Example",
		Number:          "1",
		NumberKind:      "issue",
		StartYear:       &year,
		PublicationYear: &year,
	}

	second := first
	second.BookID = "second"

	result, _ := catalogMatchReference(
		reference,
		[]ComicMatchCandidate{first, second},
	)

	if result.Status != "ambiguous" ||
		result.BookID != "" {
		t.Fatal("Ambiguous reference was resolved")
	}
}

// TestCatalogMatchingMissingYear verifies incomplete
// publication evidence cannot establish an inferred issue kind.
func TestCatalogMatchingMissingYear(t *testing.T) {
	year := 2020

	reference := ComicReference{
		Series:     "Example",
		Number:     "1",
		NumberKind: "unknown",
		StartYear:  &year,
	}

	candidate := ComicMatchCandidate{
		BookID:          "local-book",
		Series:          "Example",
		Number:          "1",
		NumberKind:      "issue",
		StartYear:       &year,
		PublicationYear: &year,
	}

	result, _ := catalogMatchReference(
		reference,
		[]ComicMatchCandidate{candidate},
	)

	if result.Status == "matched" {
		t.Fatal("Insufficient source evidence accepted")
	}
}

// TestCatalogMatchingIdle verifies unchanged snapshots
// are reused instead of repeatedly matching the catalog.
func TestCatalogMatchingIdle(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	source, list := catalogFixture()

	_, err = IndexCatalog(
		db, source,
		func(yield func(CatalogReadingList) error) error {
			return yield(list)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	first, err := ReconcileCatalogMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if first.Total != 1 ||
		first.Missing != 1 ||
		first.Pending ||
		first.Skipped {
		t.Fatalf("Unexpected initial snapshot: %+v", first)
	}

	second, err := ReconcileCatalogMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if !second.Skipped ||
		second.Missing != 1 {
		t.Fatalf("Snapshot was not reused: %+v", second)
	}

	// Uncertain comics are matched again after a restart.
	if _, err := db.Exec(`
INSERT INTO catalog_comic_matches (comic_id, status)
SELECT id, 'uncertain' FROM catalog_comics LIMIT 1
`); err != nil {
		t.Fatal(err)
	}

	if err := migrateCatalogMatching(db); err != nil {
		t.Fatal(err)
	}

	third, err := ReconcileCatalogMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if third.Skipped || third.Uncertain != 0 {
		t.Fatalf("Uncertain comics were not matched again: %+v", third)
	}
}

// TestCatalogMatchingInvalidation ensures a replaced
// catalog cannot expose its previous ownership snapshot.
func TestCatalogMatchingInvalidation(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	source, list := catalogFixture()

	produce := func(
		yield func(CatalogReadingList) error,
	) error {
		return yield(list)
	}

	if _, err := IndexCatalog(
		db, source, produce,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := ReconcileCatalogMatches(db); err != nil {
		t.Fatal(err)
	}

	source.Version = "2"

	if _, err := IndexCatalog(
		db, source, produce,
	); err != nil {
		t.Fatal(err)
	}

	result, err := GetCatalogMatchSummary(db)

	if err != nil {
		t.Fatal(err)
	}

	if !result.Pending ||
		result.Matched != 0 {
		t.Fatal("Stale ownership snapshot exposed")
	}
}

// TestCatalogMatchingUnnumbered preserves unknown source
// identities without inventing local ownership.
func TestCatalogMatchingUnnumbered(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	source, list := catalogFixture()

	list.Entries = list.Entries[:1]
	list.Entries[0].Comic.Number = ""

	_, err = IndexCatalog(
		db, source,
		func(yield func(CatalogReadingList) error) error {
			return yield(list)
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	result, err := ReconcileCatalogMatches(db)

	if err != nil {
		t.Fatal(err)
	}

	if result.Uncertain != 1 ||
		result.Matched != 0 ||
		result.Missing != 0 {
		t.Fatalf("Unexpected result: %+v", result)
	}
}
