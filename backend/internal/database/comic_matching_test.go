package database

import "testing"

// TestComicMatchingAccuracy verifies conservative matching
// across different runs, editions and incomplete metadata.
func TestComicMatchingAccuracy(t *testing.T) {
	year2011 := 2011
	year2016 := 2016

	candidates := []ComicMatchCandidate{
		{
			BookID:     "batman-2011",
			Series:     "Batman",
			Number:     "001",
			NumberKind: "issue",
			Publisher:  "DC Comics",
			StartYear:  &year2011,
		},
		{
			BookID:     "batman-2016",
			Series:     "Batman",
			Number:     "1",
			NumberKind: "issue",
			Publisher:  "DC Comics",
			StartYear:  &year2016,
		},
		{
			BookID:     "batman-annual",
			Series:     "Batman",
			Number:     "1",
			NumberKind: "annual",
			Publisher:  "DC Comics",
			StartYear:  &year2016,
		},
		{
			BookID:     "batman-variant",
			Series:     "Batman",
			Number:     "1A",
			NumberKind: "issue",
			Publisher:  "DC Comics",
			StartYear:  &year2016,
		},
	}

	tests := []struct {
		name   string
		number string
		kind   string
		year   *int
		status string
		bookID string
	}{
		{"2011Run", "1", "issue", &year2011,
			"matched", "batman-2011"},
		{"2016Run", "001", "issue", &year2016,
			"matched", "batman-2016"},
		{"UnknownRun", "1", "issue", nil,
			"ambiguous", ""},
		{"Annual", "1", "annual", &year2016,
			"matched", "batman-annual"},
		{"Variant", "1A", "issue", &year2016,
			"matched", "batman-variant"},
		{"Missing", "99", "issue", &year2016,
			"missing", ""},
		{"UnknownKind", "1", "", &year2016,
			"ambiguous", ""},
		{"InsufficientRun", "1A", "issue", nil,
			"uncertain", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := MatchComicCandidates(
				ComicReference{
					Series:     "Batman",
					Number:     test.number,
					NumberKind: test.kind,
					Publisher:  "DC Comics",
					StartYear:  test.year,
				},
				candidates,
			)

			if result.Status != test.status ||
				result.BookID != test.bookID {
				t.Fatalf("unexpected match: %+v", result)
			}
		})
	}
}

// TestComicMatchingDuplicate verifies duplicate local
// editions require an explicit user selection.
func TestComicMatchingDuplicate(t *testing.T) {
	year := 2016

	first := ComicMatchCandidate{
		BookID:     "first",
		Series:     "Batman",
		Number:     "1",
		NumberKind: "issue",
		StartYear:  &year,
	}

	second := first
	second.BookID = "second"

	result := MatchComicCandidates(
		ComicReference{
			Series:     "Batman",
			Number:     "1",
			NumberKind: "issue",
			StartYear:  &year,
		},
		[]ComicMatchCandidate{first, second},
	)

	if result.Status != "ambiguous" ||
		result.BookID != "" {
		t.Fatalf("duplicate incorrectly resolved: %+v", result)
	}
}

// The start year names the run. Sources disagree about the publication
// year of an issue, which only counts while the run is unknown.
func TestComicMatchingRun(t *testing.T) {
	year := func(value int) *int { return &value }

	for _, test := range []struct {
		start, published *int
		status           string
	}{
		{year(2010), year(2011), "matched"},
		{year(2010), year(2010), "matched"},
		{year(2010), nil, "matched"},
		{year(2011), year(2011), "missing"},
		{year(2011), year(2012), "missing"},
		{nil, year(2011), "uncertain"},
		{nil, year(2010), "missing"},
	} {
		result := MatchComicCandidates(
			ComicReference{
				Series: "The Flash", Number: "6", NumberKind: "issue",
				StartYear: year(2010), PublicationYear: year(2011),
			},
			[]ComicMatchCandidate{{
				BookID: "flash", Series: "The Flash", Number: "6", NumberKind: "issue",
				StartYear: test.start, PublicationYear: test.published,
			}},
		)

		if result.Status != test.status {
			t.Errorf("start %v, published %v: got %s, want %s",
				test.start, test.published, result.Status, test.status)
		}
	}
}
