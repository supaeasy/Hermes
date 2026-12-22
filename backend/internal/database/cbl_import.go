package database

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// ErrInvalidCBLImport indicates an invalid curated reading list.
var ErrInvalidCBLImport = errors.New("invalid CBL import")

// CBLImportEntry preserves an original imported comic reference.
type CBLImportEntry struct {
	Comic              ComicReference  `json:"comic"`
	ExternalReferences json.RawMessage `json:"externalReferences"`
	RawVolume          string          `json:"rawVolume"`
	RawYear            string          `json:"rawYear"`
}

// CBLImportInput describes a curated reading order and its
// optional explicitly selected universe.
type CBLImportInput struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	UniverseID  string           `json:"universeId"`
	Entries     []CBLImportEntry `json:"entries"`
}

// CBLImportResult summarizes a persistent reading-list import.
type CBLImportResult struct {
	TimelineID      string `json:"timelineId"`
	AlreadyImported bool   `json:"alreadyImported"`
	Imported        int    `json:"imported"`
	Matched         int    `json:"matched"`
	Missing         int    `json:"missing"`
	Ambiguous       int    `json:"ambiguous"`
	Uncertain       int    `json:"uncertain"`
}

// migrateCBLImports creates source reference storage
// independently of editable timeline entries.
func migrateCBLImports(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS cbl_imports (
    fingerprint TEXT PRIMARY KEY,
    timeline_id TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL DEFAULT (unixepoch()),

    FOREIGN KEY(timeline_id)
        REFERENCES reading_timelines(id)
        ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS cbl_import_entries (
    entry_id TEXT PRIMARY KEY,
    original_position INTEGER NOT NULL,
    reference_json TEXT NOT NULL,
    external_references TEXT NOT NULL DEFAULT '[]',
    raw_volume TEXT NOT NULL DEFAULT '',
    raw_year TEXT NOT NULL DEFAULT '',

    match_status TEXT NOT NULL
        CHECK(match_status IN (
            'matched',
            'missing',
            'ambiguous',
            'uncertain'
        )),

    match_evidence TEXT NOT NULL DEFAULT '',
    candidate_count INTEGER NOT NULL DEFAULT 0,

    FOREIGN KEY(entry_id)
        REFERENCES reading_timeline_entries(id)
        ON DELETE CASCADE
);
`)

	return err
}

// matchCBLComic applies conservative CBL-specific matching.
//
// A unique regular issue may be linked when its run is confirmed
// and its publication year does not contradict. The same applies
// to annuals if the series name says so. Other unknown issue types
// remain unresolved.
func matchCBLComic(
	reference ComicReference,
	candidates []ComicMatchCandidate,
) (ComicMatchResult, string) {
	result := MatchComicCandidates(reference, candidates)

	if result.Status == "matched" {
		return result, "explicit_identity"
	}

	if reference.NumberKind != "" &&
		reference.NumberKind != "unknown" {
		return result, ""
	}

	if result.Status != "uncertain" ||
		len(result.Candidates) != 1 {
		return result, ""
	}

	candidate := result.Candidates[0]
	evidence := ""

	switch candidate.NumberKind {
	case "issue":
		evidence = "inferred_regular_issue"
	case "annual", "":
		if strings.Contains(normalizeComicMatchText(reference.Series), "annual") {
			candidate.NumberKind = "annual"
			evidence = "inferred_annual"
		}
	}

	if evidence == "" || reference.PublicationYear == nil {
		return result, ""
	}

	// The comic catalog does not know the year of every issue.
	// Series, start year and number already name a single one.
	if candidate.PublicationYear == nil &&
		exactComicNumber(reference.StartYear, candidate.StartYear) {
		reference.PublicationYear = nil
	}

	// Preserve the source reference's original unknown kind.
	// The inferred kind is used only for this matching attempt.
	reference.NumberKind = candidate.NumberKind

	inferred := MatchComicCandidates(
		reference, []ComicMatchCandidate{candidate},
	)

	if inferred.Status != "matched" {
		return result, ""
	}

	return inferred, evidence
}

// validateCBLImport validates database import inputs
// independently of the XML parser.
func validateCBLImport(input CBLImportInput) error {
	if err := ValidateTimelineInput(TimelineInput{
		Name:        input.Name,
		Description: input.Description,
		Kind:        "custom",
	}); err != nil {
		return ErrInvalidCBLImport
	}

	if len(input.Entries) == 0 ||
		len(input.Entries) > 10000 ||
		!chronologyTextValid(input.UniverseID, 200, false) {
		return ErrInvalidCBLImport
	}

	for _, item := range input.Entries {
		comic := item.Comic

		if !chronologyTextValid(comic.Series, 500, true) ||
			!chronologyTextValid(comic.Number, 100, true) ||
			!chronologyTextValid(comic.Publisher, 200, false) ||
			!chronologyTextValid(item.RawVolume, 50, false) ||
			!chronologyTextValid(item.RawYear, 50, false) ||
			!chronologyYearValid(comic.StartYear) ||
			!chronologyYearValid(comic.PublicationYear) ||
			(comic.RunVolume != nil && *comic.RunVolume < 1) {
			return ErrInvalidCBLImport
		}

		switch comic.NumberKind {
		case "", "unknown", "issue", "annual", "volume", "chapter":
		default:
			return ErrInvalidCBLImport
		}

		if len(item.ExternalReferences) > 65536 ||
			(len(item.ExternalReferences) > 0 &&
				!json.Valid(item.ExternalReferences)) {
			return ErrInvalidCBLImport
		}
	}

	return nil
}

// cblEntryTitle creates a descriptive reference title
// without claiming to know an issue's actual story title.
func cblEntryTitle(reference ComicReference) string {
	title := strings.TrimSpace(reference.Series) +
		" #" + strings.TrimSpace(reference.Number)

	if utf8.RuneCountInString(title) > 500 {
		title = string([]rune(title)[:500])
	}

	return title
}

// ImportCBLReadingList atomically creates a curated timeline.
//
// Identical imports preserve the existing timeline, including
// manual corrections, removed entries and changed reading order.
func ImportCBLReadingList(
	db *sql.DB,
	input CBLImportInput,
) (CBLImportResult, error) {
	var result CBLImportResult

	if err := validateCBLImport(input); err != nil {
		return result, err
	}

	encoded, err := json.Marshal(input)
	if err != nil {
		return result, err
	}

	digest := sha256.Sum256(encoded)
	fingerprint := hex.EncodeToString(digest[:])

	tx, err := db.Begin()
	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	err = tx.QueryRow(`
SELECT timeline_id
FROM cbl_imports
WHERE fingerprint = ?
`, fingerprint).Scan(&result.TimelineID)

	if err == nil {
		result.AlreadyImported = true
		return result, tx.Commit()
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}

	if input.UniverseID != "" {
		var exists bool

		err := tx.QueryRow(`
SELECT EXISTS (
    SELECT 1 FROM comic_universes WHERE id = ?
)
`, input.UniverseID).Scan(&exists)

		if err != nil {
			return result, err
		}

		if !exists {
			return result, ErrInvalidCBLImport
		}
	}

	candidates, err := loadComicMatchCandidates(tx)
	if err != nil {
		return result, err
	}

	index := indexChronologyCandidates(candidates)

	timelineID, err := newTimelineID()
	if err != nil {
		return result, err
	}

	_, err = tx.Exec(`
INSERT INTO reading_timelines (
    id, name, description, kind, source
)
VALUES (?, ?, ?, 'custom', 'imported')
`,
		timelineID,
		strings.TrimSpace(input.Name),
		strings.TrimSpace(input.Description),
	)

	if err != nil {
		return result, err
	}

	_, err = tx.Exec(`
INSERT INTO cbl_imports (
    fingerprint, timeline_id
)
VALUES (?, ?)
`, fingerprint, timelineID)

	if err != nil {
		return result, err
	}

	if input.UniverseID != "" {
		_, err := tx.Exec(`
INSERT INTO universe_timelines (
    universe_id, timeline_id
)
VALUES (?, ?)
`, input.UniverseID, timelineID)

		if err != nil {
			return result, err
		}
	}

	// Prepared statements avoid recompiling SQL for every issue.
	entries, err := tx.Prepare(`
INSERT INTO reading_timeline_entries (
    id, timeline_id, book_id, position,
    title, series_name, issue_number,
    publisher, publication_year
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`)

	if err != nil {
		return result, err
	}

	defer entries.Close()

	references, err := tx.Prepare(`
INSERT INTO cbl_import_entries (
    entry_id,
    original_position,
    reference_json,
    external_references,
    raw_volume,
    raw_year,
    match_status,
    match_evidence,
    candidate_count
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
`)

	if err != nil {
		return result, err
	}

	defer references.Close()

	for position, item := range input.Entries {
		comic := item.Comic

		match, evidence := matchCBLComic(
			comic,
			index[chronologyCandidateKey(
				comic.Series, comic.Number,
			)],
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

		entryID, err := newTimelineID()
		if err != nil {
			return CBLImportResult{}, err
		}

		referenceJSON, err := json.Marshal(comic)
		if err != nil {
			return CBLImportResult{}, err
		}

		external := string(item.ExternalReferences)

		if external == "" || external == "null" {
			external = "[]"
		}

		_, err = entries.Exec(
			entryID,
			timelineID,
			bookID,
			position,
			cblEntryTitle(comic),
			comic.Series,
			comic.Number,
			comic.Publisher,
			comic.PublicationYear,
		)

		if err != nil {
			return CBLImportResult{}, err
		}

		_, err = references.Exec(
			entryID,
			position+1,
			string(referenceJSON),
			external,
			item.RawVolume,
			item.RawYear,
			match.Status,
			evidence,
			len(match.Candidates),
		)

		if err != nil {
			return CBLImportResult{}, err
		}

		result.Imported++
	}

	if err := markChronologyMatchingDirty(tx); err != nil {
		return CBLImportResult{}, err
	}

	if err := tx.Commit(); err != nil {
		return CBLImportResult{}, err
	}

	result.TimelineID = timelineID

	return result, nil
}
