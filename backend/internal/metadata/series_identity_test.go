package metadata

import (
	"testing"

	"hermes/internal/database"
)

// identityInt creates an optional integer for identity tests.
func identityInt(value int) *int {
	return &value
}

// TestSeriesIdentityStable verifies identical grouping
// information produces identical series IDs.
func TestSeriesIdentityStable(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Batman",
		Number: "1",
	}

	c := database.BookSeriesContext{
		BookID:          m.BookID,
		SeriesStartYear: identityInt(2016),
	}

	first, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	m.BookID = "book-2"
	m.Number = "25"
	m.Year = identityInt(2018)
	c.BookID = m.BookID

	second, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID {
		t.Fatal("issues from the same run were separated")
	}
}

// TestSeriesIdentitySeparation verifies distinct grouping
// attributes produce independent series identities.
func TestSeriesIdentitySeparation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*database.BookMetadata, *database.BookSeriesContext)
	}{
		{
			"DifferentRunYear",
			func(m *database.BookMetadata, c *database.BookSeriesContext) {
				c.SeriesStartYear = identityInt(2011)
			},
		},
		{
			"DifferentRunVolume",
			func(m *database.BookMetadata, c *database.BookSeriesContext) {
				c.RunVolume = identityInt(3)
			},
		},
		{
			"DifferentSeries",
			func(m *database.BookMetadata, c *database.BookSeriesContext) {
				m.Series = "Batman Beyond"
			},
		},
		{
			"DifferentPublisher",
			func(m *database.BookMetadata, c *database.BookSeriesContext) {
				m.Publisher = "Other Publisher"
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			m := database.BookMetadata{
				BookID:    "book-1",
				Series:    "Batman",
				Publisher: "DC",
			}

			c := database.BookSeriesContext{
				BookID:          m.BookID,
				SeriesStartYear: identityInt(2016),
				RunVolume:       identityInt(2),
			}

			first, err := ResolveSeriesIdentity("comics", m, c)
			if err != nil {
				t.Fatal(err)
			}

			test.change(&m, &c)

			second, err := ResolveSeriesIdentity("comics", m, c)
			if err != nil {
				t.Fatal(err)
			}

			if first.ID == second.ID {
				t.Fatal("distinct series identities were merged")
			}
		})
	}
}

// TestSeriesIdentityNormalization verifies capitalization
// and repeated whitespace do not split a series.
func TestSeriesIdentityNormalization(t *testing.T) {
	m := database.BookMetadata{
		BookID:    "book-1",
		Series:    "The Transformers",
		Publisher: "IDW Publishing",
	}

	c := database.BookSeriesContext{
		BookID: m.BookID,
	}

	first, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	m.Series = "  THE   TRANSFORMERS  "
	m.Publisher = "idw publishing"

	second, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID {
		t.Fatal("normalization produced different identities")
	}
}

// TestSeriesIdentityLibraryIsolation verifies separate
// libraries cannot accidentally share a series identity.
func TestSeriesIdentityLibraryIsolation(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Naruto",
	}

	c := database.BookSeriesContext{
		BookID: m.BookID,
	}

	first, err := ResolveSeriesIdentity("library-a", m, c)
	if err != nil {
		t.Fatal(err)
	}

	second, err := ResolveSeriesIdentity("library-b", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID == second.ID {
		t.Fatal("series identities crossed library boundaries")
	}
}

// TestSeriesIdentityIgnoresFolder verifies that issues of one
// series in different directories form one series.
func TestSeriesIdentityIgnoresFolder(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Unknown Series",
	}

	c := database.BookSeriesContext{
		BookID:     m.BookID,
		FolderPath: "Collection A/Unknown Series",
	}

	first, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	c.FolderPath = "Collection B/Unknown Series"

	second, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID {
		t.Fatal("folders separated a series")
	}
}

// TestSeriesIdentityMangaVolumes verifies different book
// numbers do not create separate manga series identities.
func TestSeriesIdentityMangaVolumes(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Naruto",
		Number: "30",
	}

	c := database.BookSeriesContext{
		BookID:     m.BookID,
		NumberKind: "volume",
		FolderPath: "Naruto",
	}

	first, err := ResolveSeriesIdentity("manga", m, c)
	if err != nil {
		t.Fatal(err)
	}

	m.Number = "56"

	second, err := ResolveSeriesIdentity("manga", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID {
		t.Fatal("manga volumes were incorrectly separated")
	}
}

// TestSeriesIdentityInvalidInput verifies incomplete
// or inconsistent grouping information is rejected.
func TestSeriesIdentityInvalidInput(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Batman",
	}

	c := database.BookSeriesContext{
		BookID: m.BookID,
	}

	if _, err := ResolveSeriesIdentity("", m, c); err == nil {
		t.Fatal("missing library ID was accepted")
	}

	c.BookID = "different-book"

	if _, err := ResolveSeriesIdentity("comics", m, c); err == nil {
		t.Fatal("mismatched book IDs were accepted")
	}

	c.BookID = m.BookID
	m.Series = ""

	if _, err := ResolveSeriesIdentity("comics", m, c); err == nil {
		t.Fatal("unknown series was accepted")
	}
}

// TestSeriesIdentityEmbeddedMangaVolumes verifies embedded
// volume numbers do not separate books within a manga series.
func TestSeriesIdentityEmbeddedMangaVolumes(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Naruto",
		Number: "30",
		Volume: identityInt(30),
	}

	c := database.BookSeriesContext{
		BookID:     m.BookID,
		NumberKind: "volume",
		FolderPath: "Naruto",
	}

	first, err := ResolveSeriesIdentity("manga", m, c)
	if err != nil {
		t.Fatal(err)
	}

	m.Number = "56"
	m.Volume = identityInt(56)

	second, err := ResolveSeriesIdentity("manga", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID {
		t.Fatal("embedded manga volumes split the series")
	}
}

// TestSeriesIdentityMissingPublisher verifies that, without
// folders as anchor, publishers keep editions of a name apart.
func TestSeriesIdentityMissingPublisher(t *testing.T) {
	m := database.BookMetadata{
		BookID:    "book-1",
		Series:    "Batman",
		Publisher: "DC",
	}

	c := database.BookSeriesContext{
		BookID:          m.BookID,
		FolderPath:      "Batman (2016)",
		SeriesStartYear: identityInt(2016),
	}

	first, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	m.Publisher = ""

	second, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID == second.ID {
		t.Fatal("editions of different publishers were merged")
	}
}

// TestSeriesIdentityFolderRunPriority verifies explicit
// folder run information survives conflicting volume hints.
func TestSeriesIdentityFolderRunPriority(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "The Transformers",
		Volume: identityInt(1),
	}

	c := database.BookSeriesContext{
		BookID:          m.BookID,
		NumberKind:      "issue",
		FolderPath:      "The Transformers v3 (2019-2022)",
		SeriesStartYear: identityInt(2019),
		RunVolume:       identityInt(3),
	}

	result, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if result.RunVolume == nil || *result.RunVolume != 3 {
		t.Fatal("explicit folder run was overwritten")
	}
}

// TestSeriesIdentityPunctuation verifies formatting
// differences do not split books within the same series.
func TestSeriesIdentityPunctuation(t *testing.T) {
	m := database.BookMetadata{
		BookID: "book-1",
		Series: "Transformers: Galaxies",
	}

	c := database.BookSeriesContext{
		BookID:     m.BookID,
		FolderPath: "Transformers Galaxies",
	}

	first, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	m.Series = "Transformers - Galaxies"

	second, err := ResolveSeriesIdentity("comics", m, c)
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID {
		t.Fatal("punctuation differences split the series")
	}
}

// TestSeriesIdentityPreserveMeaning verifies meaningful
// qualifiers remain part of the series identity.
func TestSeriesIdentityPreserveMeaning(t *testing.T) {
	pairs := [][2]string{
		{"Transformers", "Transformers (UK)"},
		{"Batman", "Batman Beyond"},
		{"Feng Shen Ji II", "Feng Shen Ji III"},
		{"Shattered Glass", "Shattered Glass II"},
	}

	for _, pair := range pairs {
		if normalizeIdentityName(pair[0]) ==
			normalizeIdentityName(pair[1]) {
			t.Fatalf("distinct names merged: %q", pair)
		}
	}
}

// TestSeriesIdentityEmbeddedYear verifies that a comic with ComicInfo
// joins the series the catalog found for its neighbours.
func TestSeriesIdentityEmbeddedYear(t *testing.T) {
	year := 1993

	embedded := database.BookMetadata{
		BookID: "a", Series: "Lobo Annual", Publisher: CatalogPublisher("DC Comics"), Volume: &year,
	}

	identified := database.BookMetadata{BookID: "b", Series: "Lobo Annual", Publisher: "DC"}

	first, err := ResolveSeriesIdentity("comics", embedded, database.BookSeriesContext{BookID: "a", NumberKind: "issue"})
	if err != nil {
		t.Fatal(err)
	}

	second, err := ResolveSeriesIdentity("comics", identified, database.BookSeriesContext{BookID: "b", SeriesStartYear: &year})
	if err != nil {
		t.Fatal(err)
	}

	if first.ID != second.ID || first.RunVolume != nil {
		t.Fatalf("separate series: %+v %+v", first, second)
	}
}
