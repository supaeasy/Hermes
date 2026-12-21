package metadata

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"hermes/internal/database"
)

// SeriesIdentity represents a proposed series grouping
// within a specific library.
type SeriesIdentity struct {
	ID        string
	LibraryID string
	Name      string
	StartYear *int
	RunVolume *int
	Publisher string
}

// seriesIdentityKey contains normalized grouping fields
// used to generate deterministic series identifiers.
type seriesIdentityKey struct {
	LibraryID string
	Name      string
	StartYear *int
	RunVolume *int
	Publisher string
}

// normalizeIdentityName normalizes whitespace and casing
// while preserving meaningful punctuation and numbering.
// normalizeIdentityName normalizes common naming variations
// for identity comparison without changing display metadata.
func normalizeIdentityName(value string) string {
	value = strings.ToLower(normalizeWhitespace(value))

	value = strings.NewReplacer(
		"\u2018", "'",
		"\u2019", "'",
		"\u2013", "-",
		"\u2014", "-",
		":", " ",
		" - ", " ",
	).Replace(value)

	return normalizeWhitespace(value)
}

// ResolveSeriesIdentity generates a provisional series
// identity from extracted metadata and validated run hints.
//
// Folders do not matter: issues of one series may lie anywhere.
func ResolveSeriesIdentity(
	libraryID string,
	metadata database.BookMetadata,
	context database.BookSeriesContext,
) (SeriesIdentity, error) {
	if strings.TrimSpace(libraryID) == "" {
		return SeriesIdentity{}, fmt.Errorf("library ID is required")
	}

	if metadata.BookID != context.BookID {
		return SeriesIdentity{}, fmt.Errorf("book IDs differ")
	}

	name := normalizeWhitespace(metadata.Series)

	if name == "" {
		return SeriesIdentity{}, fmt.Errorf("series name is unknown")
	}

	identity := SeriesIdentity{
		LibraryID: libraryID,
		Name:      name,
		StartYear: context.SeriesStartYear,
		RunVolume: context.RunVolume,
		Publisher: normalizeWhitespace(metadata.Publisher),
	}

	// Embedded volume may describe an individual collected
	// volume rather than a series run. Only use it as a run
	// hint when the numbering convention supports that.
	// ComicInfo writers usually put the start year there.
	if metadata.Volume != nil && *metadata.Volume >= 1900 {
		if identity.StartYear == nil {
			identity.StartYear = metadata.Volume
		}
	} else if identity.RunVolume == nil &&
		context.NumberKind == "issue" &&
		metadata.Volume != nil &&
		*metadata.Volume > 0 {
		identity.RunVolume = metadata.Volume
	}

	key := seriesIdentityKey{
		LibraryID: libraryID,
		Name:      normalizeIdentityName(identity.Name),
		StartYear: identity.StartYear,
		RunVolume: identity.RunVolume,
		Publisher: normalizeIdentityName(identity.Publisher),
	}

	encoded, err := json.Marshal(key)
	if err != nil {
		return SeriesIdentity{}, err
	}

	hash := sha256.Sum256(encoded)

	identity.ID = hex.EncodeToString(hash[:16])

	return identity, nil
}
