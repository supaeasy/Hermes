package database

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// ErrInvalidChronologyImport indicates an invalid structured
// chronology dataset.
var ErrInvalidChronologyImport = errors.New(
	"invalid chronology import",
)

// MaxChronologyItems bounds one chronology dataset.
const MaxChronologyItems = 50000

// ChronologyImportSource describes the origin of a dataset.
type ChronologyImportSource struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Reference string `json:"reference"`
	Version   string `json:"version"`
	Kind      string `json:"kind"`
}

// ChronologyImportItem describes a documented fictional
// placement independently of local comic availability.
type ChronologyImportItem struct {
	Key                string         `json:"key"`
	Title              string         `json:"title"`
	Comic              ComicReference `json:"comic"`
	EraID              string         `json:"eraId"`
	FictionalStartYear *int           `json:"fictionalStartYear"`
	FictionalEndYear   *int           `json:"fictionalEndYear"`
	DateLabel          string         `json:"dateLabel"`
	RelativeOrder      *int           `json:"relativeOrder"`
	Precision          string         `json:"precision"`
	Confidence         string         `json:"confidence"`
	Reference          string         `json:"reference"`
	Notes              string         `json:"notes"`
}

// ChronologyImportInput represents an explicitly sourced
// chronology dataset for one fictional continuity.
type ChronologyImportInput struct {
	Relationships []ChronologyImportRelationship `json:"relationships,omitempty"`
	ContinuityID  string                         `json:"continuityId"`
	Source        ChronologyImportSource         `json:"source"`
	Items         []ChronologyImportItem         `json:"items"`
}

// ChronologyImportResult summarizes local matching outcomes.
type ChronologyImportResult struct {
	Relationships int `json:"relationships"`
	Imported      int `json:"imported"`
	Matched       int `json:"matched"`
	Missing       int `json:"missing"`
	Ambiguous     int `json:"ambiguous"`
	Uncertain     int `json:"uncertain"`
}

// chronologyTextValid validates bounded UTF-8 text.
func chronologyTextValid(
	value string,
	maximum int,
	required bool,
) bool {
	return utf8.ValidString(value) &&
		!strings.ContainsRune(value, 0) &&
		utf8.RuneCountInString(value) <= maximum &&
		(!required || strings.TrimSpace(value) != "")
}

// chronologyYearValid validates optional publication dates.
func chronologyYearValid(year *int) bool {
	return year == nil || (*year >= 1 && *year <= 9999)
}

// validateChronologyImport rejects malformed dates,
// duplicate source identities and invalid source metadata.
func validateChronologyImport(
	input ChronologyImportInput,
) error {
	if !chronologyTextValid(input.ContinuityID, 200, true) ||
		!chronologyTextValid(input.Source.ID, 200, true) ||
		!chronologyTextValid(input.Source.Name, 200, true) ||
		!chronologyTextValid(input.Source.Reference, 2000, true) ||
		!chronologyTextValid(input.Source.Version, 200, false) ||
		len(input.Items) == 0 ||
		len(input.Items) > MaxChronologyItems {
		return ErrInvalidChronologyImport
	}

	switch input.Source.Kind {
	case "official", "curated", "metadata", "manual":
	default:
		return ErrInvalidChronologyImport
	}

	keys := make(map[string]bool)

	for _, item := range input.Items {
		comic := item.Comic

		if !chronologyTextValid(item.Key, 500, true) ||
			!chronologyTextValid(item.Title, 500, true) ||
			!chronologyTextValid(comic.Series, 500, true) ||
			!chronologyTextValid(comic.Number, 100, true) ||
			!chronologyTextValid(comic.Publisher, 200, false) ||
			!chronologyTextValid(comic.NumberKind, 30, false) ||
			!chronologyTextValid(item.EraID, 200, false) ||
			!chronologyTextValid(item.DateLabel, 200, false) ||
			!chronologyTextValid(item.Reference, 2000, false) ||
			!chronologyTextValid(item.Notes, 10000, false) ||
			!chronologyYearValid(comic.StartYear) ||
			!chronologyYearValid(comic.PublicationYear) ||
			(comic.RunVolume != nil && *comic.RunVolume < 1) {
			return ErrInvalidChronologyImport
		}

		if keys[item.Key] {
			return ErrInvalidChronologyImport
		}

		keys[item.Key] = true

		start := item.FictionalStartYear
		end := item.FictionalEndYear

		if start != nil && end != nil && *start > *end {
			return ErrInvalidChronologyImport
		}

		switch comic.NumberKind {
		case "", "unknown", "issue", "annual", "volume", "chapter":
		default:
			return ErrInvalidChronologyImport
		}

		switch item.Precision {
		case "exact":
			if start == nil ||
				(end != nil && *end != *start) {
				return ErrInvalidChronologyImport
			}

		case "approximate":
			if start == nil {
				return ErrInvalidChronologyImport
			}

		case "range":
			if start == nil || end == nil {
				return ErrInvalidChronologyImport
			}

		case "era":
			if item.EraID == "" || start != nil || end != nil {
				return ErrInvalidChronologyImport
			}

		case "relative":
			if item.RelativeOrder == nil ||
				start != nil || end != nil {
				return ErrInvalidChronologyImport
			}

		case "unknown":
			if start != nil || end != nil {
				return ErrInvalidChronologyImport
			}

		default:
			return ErrInvalidChronologyImport
		}

		switch item.Confidence {
		case "verified", "supported", "uncertain", "unverified":
		default:
			return ErrInvalidChronologyImport
		}
	}

	return validateChronologyImportRelationships(input)
}

// chronologyPlacementID generates a deterministic source
// placement identity that remains stable after rescanning.
func chronologyPlacementID(
	continuityID, sourceID, key string,
) string {
	digest := sha256.Sum256([]byte(
		continuityID + "\x00" +
			sourceID + "\x00" +
			key,
	))

	return hex.EncodeToString(digest[:])
}

// chronologyCandidateKey identifies a candidate bucket
// using normalized series and issue-number metadata.
func chronologyCandidateKey(
	series, number string,
) string {
	return normalizeComicMatchText(series) +
		"\x00" + normalizeComicMatchNumber(number)
}

// indexChronologyCandidates groups local comics so that
// each source placement only examines relevant candidates.
func indexChronologyCandidates(
	candidates []ComicMatchCandidate,
) map[string][]ComicMatchCandidate {
	result := make(map[string][]ComicMatchCandidate)

	for _, candidate := range candidates {
		key := chronologyCandidateKey(
			candidate.Series, candidate.Number,
		)

		result[key] = append(result[key], candidate)
	}

	return result
}

// ImportChronology atomically inserts or updates documented
// fictional placements and conservatively matches local comics.
//
// Source records and local candidate identities are read
// inside the same transaction. No source archives are opened.
func ImportChronology(
	db *sql.DB,
	input ChronologyImportInput,
) (ChronologyImportResult, error) {
	var result ChronologyImportResult

	if err := validateChronologyImport(input); err != nil {
		return result, err
	}

	tx, err := db.Begin()
	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	var continuityID string

	err = tx.QueryRow(`
SELECT id
FROM universe_continuities
WHERE id = ?
`, input.ContinuityID).Scan(&continuityID)

	if err != nil {
		return result, err
	}

	source := input.Source

	// An existing source identity cannot silently change
	// its declared origin or source type.
	var previousReference, previousKind string

	err = tx.QueryRow(`
SELECT reference, source_kind
FROM chronology_sources
WHERE id = ?
`, source.ID).Scan(
		&previousReference,
		&previousKind,
	)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}

	if err == nil &&
		(previousReference != source.Reference ||
			previousKind != source.Kind) {
		return result, fmt.Errorf(
			"%w: conflicting source identity",
			ErrInvalidChronologyImport,
		)
	}

	_, err = tx.Exec(`
INSERT INTO chronology_sources (
    id, name, reference, version, source_kind
)
VALUES (?, ?, ?, ?, ?)

ON CONFLICT(id) DO UPDATE SET
    name = excluded.name,
    version = excluded.version
`,
		source.ID,
		source.Name,
		source.Reference,
		source.Version,
		source.Kind,
	)

	if err != nil {
		return result, err
	}

	candidates, err := loadComicMatchCandidates(tx)

	if err != nil {
		return result, err
	}

	index := indexChronologyCandidates(candidates)

	for _, item := range input.Items {
		comic := item.Comic

		key := chronologyCandidateKey(
			comic.Series, comic.Number,
		)

		match := MatchComicCandidates(
			comic, index[key],
		)

		var bookID any

		switch match.Status {
		case "matched":
			bookID = match.BookID
			result.Matched++

		case "missing":
			result.Missing++

		case "ambiguous":
			result.Ambiguous++

		default:
			result.Uncertain++
		}

		var eraID any

		if item.EraID != "" {
			eraID = item.EraID
		}

		id := chronologyPlacementID(
			continuityID, source.ID, item.Key,
		)

		_, err := tx.Exec(`
INSERT INTO chronology_placements (
    id,
    continuity_id,
    era_id,
    source_id,
    book_id,
    title,
    series_name,
    issue_number,
    publisher,
    series_start_year,
    run_volume,
    publication_year,
    number_kind,
    fictional_start_year,
    fictional_end_year,
    date_label,
    relative_order,
    precision,
    confidence,
    source_item_key,
    source_reference,
    notes
)
VALUES (
    ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
    ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?
)

ON CONFLICT(
    continuity_id, source_id, source_item_key
) DO UPDATE SET
    era_id = excluded.era_id,
    book_id = excluded.book_id,
    title = excluded.title,
    series_name = excluded.series_name,
    issue_number = excluded.issue_number,
    publisher = excluded.publisher,
    series_start_year = excluded.series_start_year,
    run_volume = excluded.run_volume,
    publication_year = excluded.publication_year,
    number_kind = excluded.number_kind,
    fictional_start_year = excluded.fictional_start_year,
    fictional_end_year = excluded.fictional_end_year,
    date_label = excluded.date_label,
    relative_order = excluded.relative_order,
    precision = excluded.precision,
    confidence = excluded.confidence,
    source_reference = excluded.source_reference,
    notes = excluded.notes,
    updated_at = unixepoch()
`,
			id,
			continuityID,
			eraID,
			source.ID,
			bookID,
			item.Title,
			comic.Series,
			comic.Number,
			comic.Publisher,
			comic.StartYear,
			comic.RunVolume,
			comic.PublicationYear,
			comic.NumberKind,
			item.FictionalStartYear,
			item.FictionalEndYear,
			item.DateLabel,
			item.RelativeOrder,
			item.Precision,
			item.Confidence,
			item.Key,
			item.Reference,
			item.Notes,
		)

		if err != nil {
			return ChronologyImportResult{}, err
		}

		result.Imported++
	}

	// Placements the source no longer contains disappear.
	keys := make([]string, len(input.Items))
	for i, item := range input.Items {
		keys[i] = item.Key
	}

	encoded, err := json.Marshal(keys)
	if err != nil {
		return ChronologyImportResult{}, err
	}

	if _, err := tx.Exec(`
DELETE FROM chronology_placements
WHERE continuity_id = ? AND source_id = ?
  AND source_item_key NOT IN (SELECT value FROM json_each(?))
`, continuityID, source.ID, encoded); err != nil {
		return ChronologyImportResult{}, err
	}

	relationshipCount, err := importChronologyRelationships(
		tx, input,
	)

	if err != nil {
		return ChronologyImportResult{}, err
	}

	result.Relationships = relationshipCount

	if err := tx.Commit(); err != nil {
		return ChronologyImportResult{}, err
	}

	return result, nil
}
