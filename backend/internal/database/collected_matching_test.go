package database

import "testing"

// TestMatchWithCollectedEditions verifies preference,
// run isolation and ambiguity handling.
func TestMatchWithCollectedEditions(t *testing.T) {
	startYear := 2005
	publicationYear := 2005
	wrongYear := 2015

	reference := ComicReference{
		Series:          "House of M",
		Number:          "1",
		NumberKind:      "issue",
		Publisher:       "Marvel",
		StartYear:       &startYear,
		PublicationYear: &publicationYear,
	}

	contained := ComicMatchCandidate{
		BookID:          "omnibus",
		Series:          reference.Series,
		Number:          reference.Number,
		NumberKind:      reference.NumberKind,
		Publisher:       reference.Publisher,
		StartYear:       reference.StartYear,
		PublicationYear: reference.PublicationYear,
	}

	standalone := contained
	standalone.BookID = "single-issue"

	duplicate := contained
	duplicate.BookID = "another-omnibus"

	translated := standalone
	translated.HasOriginals = true

	wrongRun := contained
	wrongRun.StartYear = &wrongYear

	otherRun := wrongRun
	otherRun.BookID = "another-omnibus"

	cases := []struct {
		name       string
		reference  ComicReference
		standalone []ComicMatchCandidate
		collected  []ComicMatchCandidate
		status     string
		bookID     string
		evidence   string
	}{
		{
			name:      "CollectedOnly",
			collected: []ComicMatchCandidate{contained},
			status:    "matched",
			bookID:    "omnibus",
			evidence:  "collected_edition",
		},
		{
			name:       "PreferStandalone",
			standalone: []ComicMatchCandidate{standalone},
			collected:  []ComicMatchCandidate{contained},
			status:     "matched",
			bookID:     "single-issue",
			evidence:   "explicit_identity",
		},
		{
			name:       "OnlyLinkedOriginals",
			standalone: []ComicMatchCandidate{translated},
			status:     "missing",
		},
		{
			name:       "LinkedOriginalsBeforeTitle",
			standalone: []ComicMatchCandidate{translated},
			collected:  []ComicMatchCandidate{contained},
			status:     "matched",
			bookID:     "omnibus",
			evidence:   "collected_edition",
		},
		{
			name: "MultipleCollections",
			collected: []ComicMatchCandidate{
				contained, duplicate,
			},
			status:   "matched",
			bookID:   "omnibus",
			evidence: "collected_edition",
		},
		{
			name: "DifferentRuns",
			reference: ComicReference{
				Series: reference.Series, Number: reference.Number,
				NumberKind: reference.NumberKind,
			},
			collected: []ComicMatchCandidate{
				contained, otherRun,
			},
			status:   "ambiguous",
			evidence: "multiple_collected_editions",
		},
		{
			name:      "WrongRun",
			collected: []ComicMatchCandidate{wrongRun},
			status:    "missing",
		},
		{
			name:   "MissingIssue",
			status: "missing",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wanted := reference
			if tc.reference.Series != "" {
				wanted = tc.reference
			}

			result, evidence := matchWithCollectedEditions(
				wanted,
				tc.standalone,
				tc.collected,
				true,
			)

			if result.Status != tc.status ||
				result.BookID != tc.bookID ||
				evidence != tc.evidence {
				t.Fatalf(
					"result = %+v; evidence = %q",
					result, evidence,
				)
			}
		})
	}
}
