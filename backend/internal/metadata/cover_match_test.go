package metadata

import (
	"testing"

	"hermes/internal/database"
)

func TestApplyCoverMatch(t *testing.T) {
	start, year := 1997, 1998
	match := database.CoverMatch{
		IssueID: 1, Series: "Lobo", Number: "4", Publisher: "Dino Verlag",
		Language: "de", StartYear: &start, Year: &year,
	}

	result := ExtractionResult{Metadata: database.BookMetadata{
		BookID: "a", Title: "LOBO#004", Source: database.MetadataSourceFilename,
	}}
	applyCoverMatch(&result, match)

	prepared, err := PrepareSeriesAssignment("library", "Lobo/LOBO#004.cbr", result)
	if err != nil {
		t.Fatal(err)
	}

	if prepared.Series == nil || prepared.Series.Name != "Lobo" ||
		*prepared.Series.StartYear != 1997 || *prepared.Metadata.Year != 1998 ||
		prepared.Context.NumberKind != "issue" {
		t.Fatalf("match not applied: %+v", prepared)
	}

	embedded := ExtractionResult{Metadata: database.BookMetadata{
		Series: "Own", Source: database.MetadataSourceComicInfo,
	}}
	applyCoverMatch(&embedded, match)

	if embedded.Metadata.Series != "Own" {
		t.Fatal("embedded metadata was replaced")
	}

	match.Reason = database.ManualMatch
	applyCoverMatch(&embedded, match)

	if embedded.Metadata.Series != "Lobo" {
		t.Fatal("choice by hand was ignored")
	}
}

// Comics of an own series belong together wherever they lie, whatever
// their files say.
func TestApplyOwnSeries(t *testing.T) {
	volume := 2
	match := database.CoverMatch{Series: "Fan Tales", Reason: database.OwnMatch}

	prepare := func(path, number string, embedded bool) PreparedMetadata {
		t.Helper()

		result := ExtractionResult{
			Filename: ParseFilename(path), Folder: ParseFolderContext(path),
			Metadata: database.BookMetadata{BookID: "a", Title: "The Origin", Source: database.MetadataSourceFilename},
		}

		if embedded {
			result.Metadata.Source, result.Metadata.Series = database.MetadataSourceComicInfo, "Batman"
			result.Metadata.Volume, result.Metadata.Language = &volume, "de"
		}

		match.Number = number
		applyCoverMatch(&result, match)

		prepared, err := PrepareSeriesAssignment("library", path, result)
		if err != nil || prepared.Series == nil {
			t.Fatalf("%s: %+v, %v", path, prepared, err)
		}

		return prepared
	}

	first := prepare("Fan Tales (2010)/a 1.cbz", "1", false)
	second := prepare("Batman v3/b.cbz", "2", true)
	extra := prepare("c.cbz", "", false)

	if first.Series.ID != second.Series.ID || first.Series.ID != extra.Series.ID || first.Series.StartYear != nil {
		t.Fatalf("different series: %+v, %+v, %+v", first.Series, second.Series, extra.Series)
	}

	if second.Context.NumberKind != "issue" || second.Metadata.Language != "de" {
		t.Fatalf("embedded: %+v", second)
	}

	if extra.Metadata.Title != "The Origin" {
		t.Fatalf("title without a number: %q", extra.Metadata.Title)
	}
}
