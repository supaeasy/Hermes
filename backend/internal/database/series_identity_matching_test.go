package database

import (
	"testing"
)

// TestSeriesIdentityEffectiveMatching verifies confirmed
// run information reaches the comic matching engine.
func TestSeriesIdentityEffectiveMatching(t *testing.T) {
	db, metadata, series := createSeriesMembershipTest(t)
	context := sampleSeriesContext(metadata.BookID)

	metadata.Publisher = ""
	metadata.Year = nil

	context.SeriesStartYear = nil
	context.SeriesEndYear = nil
	context.RunVolume = nil

	series.Publisher = ""
	series.StartYear = nil
	series.RunVolume = nil

	if err := SavePreparedMetadata(
		db, metadata, context, &series,
	); err != nil {
		t.Fatal(err)
	}

	year := 2019

	reference := ComicReference{
		Series:     metadata.Series,
		Number:     metadata.Number,
		NumberKind: context.NumberKind,
		Publisher:  "IDW",
		StartYear:  &year,
	}

	check := func(expected string) {
		t.Helper()

		candidates, err := LoadComicMatchCandidates(db)
		if err != nil {
			t.Fatal(err)
		}

		result := MatchComicCandidates(reference, candidates)

		if result.Status != expected {
			t.Fatalf(
				"Expected %s, got %s: %+v",
				expected, result.Status, result,
			)
		}

		if expected == "matched" &&
			result.BookID != metadata.BookID {
			t.Fatal("Incorrect book matched")
		}
	}

	check("uncertain")

	if err := SaveSeriesIdentityOverride(
		db, SeriesIdentityOverride{
			SeriesID:  series.ID,
			Publisher: "IDW",
			StartYear: year,
			Evidence:  "Confirmed test run",
		},
	); err != nil {
		t.Fatal(err)
	}

	check("matched")

	// Refreshing unchanged metadata preserves confirmation.
	if err := SavePreparedMetadata(
		db, metadata, context, &series,
	); err != nil {
		t.Fatal(err)
	}

	check("matched")

	// Replacing the archive invalidates its confirmation.
	metadata.SourceModified++

	if _, err := db.Exec(`
UPDATE books SET modified = ? WHERE id = ?
`, metadata.SourceModified, metadata.BookID); err != nil {
		t.Fatal(err)
	}

	if err := SavePreparedMetadata(
		db, metadata, context, &series,
	); err != nil {
		t.Fatal(err)
	}

	check("uncertain")

	// Reconfirmation establishes the new archive identity.
	if err := SaveSeriesIdentityOverride(
		db, SeriesIdentityOverride{
			SeriesID:  series.ID,
			Publisher: "IDW",
			StartYear: year,
			Evidence:  "Reconfirmed replacement",
		},
	); err != nil {
		t.Fatal(err)
	}

	check("matched")

	if err := ResetSeriesIdentityOverride(
		db, series.ID,
	); err != nil {
		t.Fatal(err)
	}

	check("uncertain")

	// Linked originals are reported for the current file only.
	if _, err := db.Exec(`
INSERT INTO collected_editions (book_id, source, reference, source_modified, source_size)
SELECT id, 'test', 'test', modified, size FROM books;
INSERT INTO collected_edition_issues (book_id, position, match_key, reference_json)
SELECT book_id, 1, 'key', '{}' FROM collected_editions;
`); err != nil {
		t.Fatal(err)
	}

	hasOriginals := func(expected bool) {
		t.Helper()

		candidates, err := LoadComicMatchCandidates(db)
		if err != nil {
			t.Fatal(err)
		}

		if len(candidates) != 1 || candidates[0].HasOriginals != expected {
			t.Fatalf("linked originals, want %v: %+v", expected, candidates)
		}
	}

	hasOriginals(true)

	if _, err := db.Exec(`UPDATE collected_editions SET source_size = source_size + 1`); err != nil {
		t.Fatal(err)
	}

	hasOriginals(false)
}

// TestSeriesIdentityNewMemberIsolation verifies that newly
// added books cannot inherit an earlier confirmation.
func TestSeriesIdentityNewMemberIsolation(t *testing.T) {
	db, metadata, series := createSeriesMembershipTest(t)
	context := sampleSeriesContext(metadata.BookID)

	metadata.Publisher = ""
	metadata.Year = nil
	context.SeriesStartYear = nil
	context.SeriesEndYear = nil
	context.RunVolume = nil
	series.Publisher = ""
	series.StartYear = nil
	series.RunVolume = nil

	if err := SavePreparedMetadata(
		db, metadata, context, &series,
	); err != nil {
		t.Fatal(err)
	}

	if err := SaveSeriesIdentityOverride(
		db, SeriesIdentityOverride{
			SeriesID:  series.ID,
			Publisher: "IDW",
			StartYear: 2019,
			Evidence:  "Original membership",
		},
	); err != nil {
		t.Fatal(err)
	}

	originalID := metadata.BookID

	_, err := db.Exec(`
INSERT INTO books (
    id, title, path, relative_path,
    format, size, modified, library_id
)
VALUES (
    'new-series-member', 'New Comic',
    'new-series-member.cbz',
    'new-series-member.cbz',
    'cbz', ?, ?, 'default'
)
`, metadata.SourceSize, metadata.SourceModified)

	if err != nil {
		t.Fatal(err)
	}

	metadata.BookID = "new-series-member"
	metadata.Number = "999"
	context.BookID = metadata.BookID

	if err := SavePreparedMetadata(
		db, metadata, context, &series,
	); err != nil {
		t.Fatal(err)
	}

	candidates, err := LoadComicMatchCandidates(db)
	if err != nil {
		t.Fatal(err)
	}

	originalFound := false
	newFound := false

	for _, candidate := range candidates {
		switch candidate.BookID {
		case originalID:
			originalFound = true

			if candidate.StartYear == nil ||
				*candidate.StartYear != 2019 {
				t.Fatal("Original confirmation was lost")
			}

		case "new-series-member":
			newFound = true

			if candidate.StartYear != nil {
				t.Fatal("Unconfirmed book inherited identity")
			}
		}
	}

	if !originalFound || !newFound {
		t.Fatal("Expected candidates were not returned")
	}
}
