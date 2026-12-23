package metadata

import (
	"errors"
	"fmt"
	"strings"

	"hermes/internal/archive"
	"hermes/internal/database"
)

// ExtractionResult combines descriptive metadata with
// provisional series information and extraction warnings.
//
// Folder hints are kept separate until series resolution
// can establish a reliable grouping identity.
type ExtractionResult struct {
	Metadata database.BookMetadata
	Filename ParsedFilename
	Folder   FolderContext
	Warnings []string

	// SeriesStartYear comes from a cover match and replaces
	// folder hints about the series run.
	SeriesStartYear *int
}

// ExtractBookMetadata reads embedded metadata and combines
// it with conservative filename-based fallback information.
//
// The original archive is never modified. Source identity
// is retained for validation before database publication.
func ExtractBookMetadata(
	book database.BookRecord,
) (ExtractionResult, error) {
	return extractBookMetadataWithReader(
		book,
		func() ([]byte, error) {
			return archive.ReadComicInfo(book.Path)
		},
	)
}

func extractBookMetadataWithReader(
	book database.BookRecord,
	readComicInfo func() ([]byte, error),
) (ExtractionResult, error) {

	filename := ParseFilename(book.RelativePath)

	result := ExtractionResult{
		Filename: filename,
		Folder: ParseFolderContext(
			book.RelativePath,
		),
		Warnings: make([]string, 0),
	}

	result.Metadata = database.BookMetadata{
		BookID:         book.ID,
		Title:          filename.Title,
		Series:         filename.Series,
		Number:         filename.Number,
		Year:           filename.Year,
		Source:         database.MetadataSourceFilename,
		SourceModified: book.Modified,
		SourceSize:     book.Size,
	}

	data, err := readComicInfo()

	if errors.Is(err, archive.ErrComicInfoNotFound) {
		return result, nil
	}

	if errors.Is(err, archive.ErrComicInfoTooLarge) ||
		errors.Is(err, archive.ErrAmbiguousComicInfo) {

		result.Warnings = append(
			result.Warnings, err.Error(),
		)

		return result, nil
	}

	if err != nil {
		return result, fmt.Errorf(
			"read archive metadata: %w", err,
		)
	}

	embedded, err := ParseComicInfo(data)

	if err != nil {
		result.Warnings = append(
			result.Warnings, err.Error(),
		)

		return result, nil
	}

	result.Metadata = mergeEmbeddedMetadata(
		result.Metadata,
		embedded,
	)

	return result, nil
}

// applyCoverMatch replaces filename guesses with the catalog
// issue whose cover equals the first page.
func applyCoverMatch(
	result *ExtractionResult,
	match database.CoverMatch,
) {
	own := match.Reason == database.OwnMatch

	// Embedded metadata only gives way to a choice made by hand.
	if result.Metadata.Source != database.MetadataSourceFilename && match.Reason != database.ManualMatch && !own {
		return
	}

	result.Metadata.Series = match.Series
	result.Metadata.Number = match.Number
	result.Metadata.Publisher = match.Publisher

	if own {
		// Only what was entered decides which comics share a series.
		result.Folder = FolderContext{}
		result.Metadata.Volume = nil
		result.Filename.Series, result.Filename.Number = match.Series, match.Number
	} else {
		result.Metadata.Language = match.Language
	}

	if match.Year != nil {
		result.Metadata.Year = match.Year
	}

	if match.Number != "" {
		result.Filename.Kind = NumberKindIssue
	} else {
		// One-shots are shown by their name alone. An own series may hold
		// several comics without a number, which keep their titles.
		if !own {
			result.Metadata.Title = match.Series
		}
		result.Filename.Kind = NumberKindUnknown
	}

	result.SeriesStartYear = match.StartYear
}

// applyDetails adds what the catalog says about an identified comic
// or the issues inside a collection. It never replaces the series,
// the number or embedded metadata.
func applyDetails(
	result *ExtractionResult,
	details database.BookMetadata,
) {
	m := &result.Metadata

	if m.Source != database.MetadataSourceFilename {
		return
	}

	// Numbered issues are listed as "Series #1", so the title is free.
	if details.Title != "" && result.Filename.Kind == NumberKindIssue {
		m.Title = details.Title
	}

	if m.Language == "" {
		m.Language = details.Language
	}

	if m.Year == nil {
		m.Year = details.Year
	}

	if m.Year != nil && details.Year != nil && *m.Year == *details.Year {
		m.Month, m.Day = details.Month, details.Day
	}

	m.Imprint = details.Imprint
	m.Writer = details.Writer
	m.Penciller = details.Penciller
	m.Inker = details.Inker
	m.Colorist = details.Colorist
	m.Letterer = details.Letterer
	m.CoverArtist = details.CoverArtist
	m.Editor = details.Editor
	m.Genre = details.Genre
	m.Characters = details.Characters
	m.Teams = details.Teams
	m.StoryArc = details.StoryArc
	m.Summary = details.Summary
	m.AgeRating = details.AgeRating
	m.WebReference = details.WebReference
}

// publisherAliases maps publisher names of embedded metadata to the
// names the comic catalog uses, so one series stays one series.
var publisherAliases = map[string]string{
	"dc comics":         "DC",
	"marvel comics":     "Marvel",
	"image comics":      "Image",
	"dark horse comics": "Dark Horse",
}

// CatalogPublisher returns the catalog name of a publisher.
func CatalogPublisher(name string) string {
	if alias, ok := publisherAliases[strings.ToLower(strings.TrimSpace(name))]; ok {
		return alias
	}

	return name
}

// mergeEmbeddedMetadata gives embedded descriptive fields
// priority while retaining useful filename-derived values.
//
// Series run hints are intentionally not copied into
// publication dates or ComicInfo volume fields.
func mergeEmbeddedMetadata(
	fallback database.BookMetadata,
	embedded database.BookMetadata,
) database.BookMetadata {
	embedded.BookID = fallback.BookID
	embedded.SourceModified = fallback.SourceModified
	embedded.SourceSize = fallback.SourceSize

	if strings.TrimSpace(embedded.Title) == "" {
		embedded.Title = fallback.Title
	}

	if strings.TrimSpace(embedded.Series) == "" {
		embedded.Series = fallback.Series
	}

	if strings.TrimSpace(embedded.Number) == "" {
		embedded.Number = fallback.Number
	}

	if embedded.Year == nil {
		embedded.Year = fallback.Year
	}

	embedded.Source = database.MetadataSourceComicInfo
	embedded.Publisher = CatalogPublisher(embedded.Publisher)

	return embedded
}
