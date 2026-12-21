package metadata

import (
	"path"
	"strings"

	"hermes/internal/database"
)

// PreparedMetadata contains extracted metadata, series
// context and an optional proposed series assignment.
//
// Preparing metadata does not modify the database.
type PreparedMetadata struct {
	Metadata database.BookMetadata
	Context  database.BookSeriesContext
	Series   *database.SeriesRecord
}

// PrepareBookMetadata extracts descriptive information
// and prepares a proposed series assignment.
//
// Books with unknown series names remain ungrouped rather
// than being assigned an invented series identity.
func PrepareBookMetadata(
	libraryID string,
	book database.BookRecord,
) (PreparedMetadata, error) {
	extracted, err := ExtractBookMetadata(book)
	if err != nil {
		return PreparedMetadata{}, err
	}

	return PrepareSeriesAssignment(
		libraryID, book.RelativePath, extracted,
	)
}

// PrepareSeriesAssignment reconciles extracted metadata
// with provisional folder and numbering information.
//
// This function performs no filesystem or database writes.
func PrepareSeriesAssignment(
	libraryID string,
	relativePath string,
	extracted ExtractionResult,
) (PreparedMetadata, error) {
	folderPath := path.Dir(
		strings.ReplaceAll(relativePath, "\\", "/"),
	)

	if folderPath == "." {
		folderPath = ""
	}

	context := database.BookSeriesContext{
		BookID:     extracted.Metadata.BookID,
		NumberKind: string(extracted.Filename.Kind),
		FolderName: extracted.Folder.Directory,
		FolderPath: folderPath,
		Warnings: append(
			[]string{}, extracted.Warnings...,
		),
	}

	// Only accept run hints when the parent directory
	// provides a plausible match for the detected series.
	if folderMatchesSeries(
		extracted.Folder.Directory,
		extracted.Metadata.Series,
	) {
		context.SeriesStartYear = extracted.Folder.StartYear
		context.SeriesEndYear = extracted.Folder.EndYear
		context.RunVolume = extracted.Folder.RunVolume
	}

	if extracted.SeriesStartYear != nil {
		context.SeriesStartYear = extracted.SeriesStartYear
		context.SeriesEndYear = nil
		context.RunVolume = nil
	}

	// Filename numbering should not override conflicting
	// embedded issue or series identifiers.
	if extracted.Metadata.Source == database.MetadataSourceComicInfo {
		if normalizeIdentityName(extracted.Metadata.Series) !=
			normalizeIdentityName(extracted.Filename.Series) ||
			normalizeIssueNumber(extracted.Metadata.Number) !=
				normalizeIssueNumber(extracted.Filename.Number) {
			context.NumberKind = ""
		}
	}

	prepared := PreparedMetadata{
		Metadata: extracted.Metadata,
		Context:  context,
	}

	if strings.TrimSpace(extracted.Metadata.Series) == "" {
		return prepared, nil
	}

	identity, err := ResolveSeriesIdentity(
		libraryID,
		extracted.Metadata,
		context,
	)

	if err != nil {
		return PreparedMetadata{}, err
	}

	prepared.Series = &database.SeriesRecord{
		ID:        identity.ID,
		LibraryID: identity.LibraryID,
		Name:      identity.Name,
		Publisher: identity.Publisher,
		StartYear: identity.StartYear,
		RunVolume: identity.RunVolume,
	}

	return prepared, nil
}

// folderMatchesSeries checks whether a directory plausibly
// describes the detected series rather than a collection
// or unrelated publisher folder.
func folderMatchesSeries(
	folder string,
	series string,
) bool {
	folder = normalizeIdentityName(stripFolderOrderPrefix(folder))
	series = normalizeIdentityName(series)

	if folder == "" || series == "" {
		return false
	}

	if folder == series {
		return true
	}

	for _, separator := range []string{
		" ", "-", "_", "(",
	} {
		if strings.HasPrefix(folder, series+separator) {
			return true
		}
	}

	return false
}
