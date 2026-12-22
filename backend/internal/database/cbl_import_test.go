package database

import "testing"

// TestCBLImportPersistence verifies original sequence,
// missing entries and idempotent imports.
func TestCBLImportPersistence(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	input := CBLImportInput{
		Name:       "Example crossover",
		UniverseID: "marvel",
		Entries: []CBLImportEntry{
			{Comic: ComicReference{
				Series:     "Example A",
				Number:     "10",
				NumberKind: "unknown",
			}},
			{Comic: ComicReference{
				Series:     "Example B",
				Number:     "2",
				NumberKind: "unknown",
			}},
		},
	}

	first, err := ImportCBLReadingList(db, input)
	if err != nil {
		t.Fatal(err)
	}

	if first.Imported != 2 || first.Missing != 2 {
		t.Fatalf("Unexpected import: %+v", first)
	}

	detail, err := GetTimelineDetail(db, first.TimelineID)
	if err != nil {
		t.Fatal(err)
	}

	if len(detail.Entries) != 2 ||
		detail.Entries[0].IssueNumber != "10" ||
		detail.Entries[1].IssueNumber != "2" ||
		detail.NextEntryID != detail.Entries[0].ID {
		t.Fatalf("Incorrect reading order: %+v", detail)
	}

	// A repeated import must not restore a manually removed entry.
	if err := RemoveTimelineEntry(
		db, first.TimelineID, detail.Entries[1].ID,
	); err != nil {
		t.Fatal(err)
	}

	second, err := ImportCBLReadingList(db, input)
	if err != nil {
		t.Fatal(err)
	}

	if !second.AlreadyImported ||
		second.TimelineID != first.TimelineID {
		t.Fatalf("Duplicate import: %+v", second)
	}

	detail, err = GetTimelineDetail(db, first.TimelineID)
	if err != nil {
		t.Fatal(err)
	}

	if len(detail.Entries) != 1 {
		t.Fatal("Manual timeline modification was overwritten")
	}
}

// TestCBLImportInvalidUniverse verifies invalid associations
// cannot create partially imported reading timelines.
func TestCBLImportInvalidUniverse(t *testing.T) {
	db, err := Open(t.TempDir() + "/hermes.db")
	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	_, err = ImportCBLReadingList(db, CBLImportInput{
		Name:       "Example",
		UniverseID: "nonexistent",
		Entries: []CBLImportEntry{
			{Comic: ComicReference{
				Series: "Example",
				Number: "1",
			}},
		},
	})

	if err == nil {
		t.Fatal("Invalid universe accepted")
	}

	var count int

	err = db.QueryRow(`
SELECT COUNT(*) FROM reading_timelines
`).Scan(&count)

	if err != nil || count != 0 {
		t.Fatalf("Partial import: %d, %v", count, err)
	}
}

// TestCBLConservativeMatching verifies inferred regular
// issues require strong run and publication-year evidence.
func TestCBLConservativeMatching(t *testing.T) {
	start := 2016
	published := 2017

	reference := ComicReference{
		Series:          "Example",
		Number:          "1",
		NumberKind:      "unknown",
		StartYear:       &start,
		PublicationYear: &published,
	}

	candidate := ComicMatchCandidate{
		BookID:          "owned",
		Series:          "Example",
		Number:          "001",
		NumberKind:      "issue",
		StartYear:       &start,
		PublicationYear: &published,
	}

	result, evidence := matchCBLComic(
		reference, []ComicMatchCandidate{candidate},
	)

	if result.Status != "matched" ||
		evidence != "inferred_regular_issue" {
		t.Fatalf("Unexpected match: %+v", result)
	}

	annual := candidate
	annual.BookID = "annual"
	annual.NumberKind = "annual"

	result, _ = matchCBLComic(
		reference,
		[]ComicMatchCandidate{candidate, annual},
	)

	if result.Status != "ambiguous" {
		t.Fatal("Annual ambiguity was ignored")
	}

	result, _ = matchCBLComic(
		reference, []ComicMatchCandidate{annual},
	)

	if result.Status != "uncertain" {
		t.Fatal("Annual matched without being named as one")
	}

	namedReference, namedAnnual := reference, annual
	namedReference.Series = "Example Annual"
	namedAnnual.Series = "Example Annual"

	for _, kind := range []string{"annual", ""} {
		namedAnnual.NumberKind = kind

		result, evidence = matchCBLComic(
			namedReference, []ComicMatchCandidate{namedAnnual},
		)

		if result.Status != "matched" || evidence != "inferred_annual" {
			t.Fatalf("Named annual of kind %q not matched: %+v", kind, result)
		}
	}

	// The comic catalog lacks the year of some issues.
	undated := candidate
	undated.PublicationYear = nil

	result, _ = matchCBLComic(
		reference, []ComicMatchCandidate{undated},
	)

	if result.Status != "matched" {
		t.Fatal("Issue of a confirmed run needs no year")
	}

	undated.StartYear = nil

	result, _ = matchCBLComic(
		reference, []ComicMatchCandidate{undated},
	)

	if result.Status != "uncertain" {
		t.Fatal("Undated issue of an unknown run matched")
	}

	reference.PublicationYear = nil

	result, _ = matchCBLComic(
		reference, []ComicMatchCandidate{candidate},
	)

	if result.Status != "uncertain" {
		t.Fatal("Incomplete identity incorrectly matched")
	}
}
