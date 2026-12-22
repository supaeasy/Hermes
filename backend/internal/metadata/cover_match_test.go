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
