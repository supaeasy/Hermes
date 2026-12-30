package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ErrCollectedEditionExists indicates that automatic
// enrichment would replace existing sourced contents.
var ErrCollectedEditionExists = errors.New(
	"collected edition already exists",
)

// CollectedIssue identifies an original issue contained
// within a verified local collected edition.
//
// PageStart remains nil until an actual page boundary
// has been established.
type CollectedIssue struct {
	Comic     ComicReference `json:"comic"`
	PageStart *int           `json:"pageStart"`
	// CatalogID is known only for issues named by a person.
	CatalogID int64 `json:"-"`
}

// CollectedEdition describes sourced contents associated
// with the current identity of a local archive.
type CollectedEdition struct {
	BookID         string           `json:"bookId"`
	Source         string           `json:"source"`
	Reference      string           `json:"reference"`
	SourceModified int64            `json:"sourceModified"`
	SourceSize     int64            `json:"sourceSize"`
	Issues         []CollectedIssue `json:"issues"`
}

// migrateCollectedEditions stores verified contents
// without altering comic archives or reading progress.
func migrateCollectedEditions(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = tx.Exec(`
CREATE TABLE IF NOT EXISTS collected_editions (
    book_id TEXT PRIMARY KEY,
    source TEXT NOT NULL,
    reference TEXT NOT NULL,
    source_modified INTEGER NOT NULL,
    source_size INTEGER NOT NULL,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),

    FOREIGN KEY(book_id) REFERENCES books(id)
        ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS collected_edition_issues (
    book_id TEXT NOT NULL,
    position INTEGER NOT NULL CHECK(position > 0),
    match_key TEXT NOT NULL,
    reference_json TEXT NOT NULL,
    page_start INTEGER CHECK(page_start >= 1),

    PRIMARY KEY(book_id, position),

    FOREIGN KEY(book_id)
        REFERENCES collected_editions(book_id)
        ON DELETE CASCADE
) WITHOUT ROWID;

-- Comics of their own that are also part of a collection.
CREATE TABLE IF NOT EXISTS contained_books (
    collection_id TEXT NOT NULL REFERENCES books(id) ON UPDATE CASCADE ON DELETE CASCADE,
    book_id TEXT NOT NULL REFERENCES books(id) ON UPDATE CASCADE ON DELETE CASCADE,

    PRIMARY KEY(collection_id, book_id)
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS idx_collected_issues_match
ON collected_edition_issues(match_key);

CREATE TABLE IF NOT EXISTS collected_issue_locations (
    book_id TEXT NOT NULL,
    position INTEGER NOT NULL,
    page_start INTEGER NOT NULL CHECK(page_start >= 1),
    cover_page INTEGER CHECK(cover_page >= 1),
    evidence TEXT NOT NULL CHECK(evidence IN (
        'explicit_issue_folder',
        'comicinfo_issue_bookmark',
        'corroborated_issue_boundary',
        'manual'
    )),
    source_modified INTEGER NOT NULL,
    source_size INTEGER NOT NULL,
    detected_at INTEGER NOT NULL DEFAULT (unixepoch()),

    PRIMARY KEY(book_id, position),

    FOREIGN KEY(book_id, position)
        REFERENCES collected_edition_issues(book_id, position)
        ON DELETE CASCADE
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS collected_location_scans (
    book_id TEXT PRIMARY KEY,
    source_modified INTEGER NOT NULL,
    source_size INTEGER NOT NULL,
    detector_version INTEGER NOT NULL,
    checked_at INTEGER NOT NULL DEFAULT (unixepoch()),

    FOREIGN KEY(book_id)
        REFERENCES collected_editions(book_id)
        ON DELETE CASCADE
) WITHOUT ROWID;

CREATE TRIGGER IF NOT EXISTS trg_collected_location_scan_deleted
AFTER DELETE ON collected_edition_issues
BEGIN
    DELETE FROM collected_location_scans
    WHERE book_id = OLD.book_id;
END;

CREATE TRIGGER IF NOT EXISTS trg_collected_location_identity_changed
AFTER UPDATE OF reference_json, match_key
ON collected_edition_issues
WHEN OLD.reference_json IS NOT NEW.reference_json
  OR OLD.match_key IS NOT NEW.match_key
BEGIN
    DELETE FROM collected_issue_locations
    WHERE book_id = OLD.book_id
      AND position = OLD.position;

    DELETE FROM collected_location_scans
    WHERE book_id = OLD.book_id;
END;

CREATE TRIGGER IF NOT EXISTS trg_collected_location_issue_added
AFTER INSERT ON collected_edition_issues
BEGIN
    DELETE FROM collected_location_scans
    WHERE book_id = NEW.book_id;
END;
`)

	if err != nil {
		return err
	}

	for _, table := range []string{
		"collected_editions",
		"collected_edition_issues",
	} {
		for _, operation := range []string{
			"INSERT", "UPDATE", "DELETE",
		} {
			query := fmt.Sprintf(`
CREATE TRIGGER IF NOT EXISTS dirty_%s_%s
AFTER %s ON %s
BEGIN
    UPDATE catalog_matching_state
    SET dirty = 1 WHERE id = 1 AND dirty = 0;

    UPDATE chronology_matching_state
    SET dirty = 1 WHERE id = 1 AND dirty = 0;
END;
`, table, operation, operation, table)

			if _, err := tx.Exec(query); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// ValidateCollectedEdition rejects incomplete identities,
// malformed issue references and unsupported page boundaries.
func ValidateCollectedEdition(input CollectedEdition) error {
	if !chronologyTextValid(input.BookID, 200, true) ||
		!chronologyTextValid(input.Source, 200, true) ||
		!chronologyTextValid(input.Reference, 2000, true) ||
		input.SourceSize <= 0 ||
		len(input.Issues) == 0 ||
		len(input.Issues) > 2000 {
		return fmt.Errorf("invalid collected edition")
	}

	seen := make(map[string]bool)

	for _, issue := range input.Issues {
		comic := issue.Comic

		if !chronologyTextValid(comic.Series, 500, true) ||
			!chronologyTextValid(comic.Number, 100, true) ||
			!chronologyTextValid(comic.Publisher, 200, false) ||
			!chronologyYearValid(comic.StartYear) ||
			!chronologyYearValid(comic.PublicationYear) ||
			(comic.StartYear == nil && comic.RunVolume == nil) ||
			(comic.RunVolume != nil && *comic.RunVolume < 1) {
			return fmt.Errorf("incomplete collected issue identity")
		}

		switch comic.NumberKind {
		case "issue", "annual":
		default:
			return fmt.Errorf("invalid collected issue kind")
		}

		if issue.PageStart != nil && *issue.PageStart < 1 {
			return fmt.Errorf("invalid collected issue page")
		}

		normalized := comic
		normalized.Series = normalizeComicMatchText(comic.Series)
		normalized.Number = normalizeComicMatchNumber(comic.Number)
		normalized.Publisher = normalizeComicMatchText(comic.Publisher)

		encoded, err := json.Marshal(normalized)
		if err != nil {
			return err
		}

		key := string(encoded)

		if seen[key] {
			return fmt.Errorf("duplicate collected issue")
		}

		seen[key] = true
	}

	return nil
}

// SaveCollectedEdition atomically replaces sourced contents
// associated with a current available local archive.
func SaveCollectedEdition(
	db *sql.DB,
	input CollectedEdition,
) error {
	return saveCollectedEdition(db, input, false)
}

// SaveCollectedEditionIfAbsent atomically inserts sourced
// contents without replacing an existing collection.
func SaveCollectedEditionIfAbsent(
	db *sql.DB,
	input CollectedEdition,
) error {
	return saveCollectedEdition(db, input, true)
}

// saveCollectedEdition validates and persists contents
// inside a single transaction.
func saveCollectedEdition(
	db *sql.DB,
	input CollectedEdition,
	onlyIfAbsent bool,
) error {
	if err := ValidateCollectedEdition(input); err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if onlyIfAbsent {
		var exists bool

		err := tx.QueryRow(`
SELECT EXISTS (
    SELECT 1
    FROM collected_editions
    WHERE book_id = ?
)
`, input.BookID).Scan(&exists)

		if err != nil {
			return err
		}

		if exists {
			return ErrCollectedEditionExists
		}
	}

	var pageCount int

	err = tx.QueryRow(`
SELECT page_count
FROM books
WHERE id = ?
  AND available = 1
  AND modified = ?
  AND size = ?
  AND lower(format) IN ('cbz', 'cbr', 'pdf')
`, input.BookID,
		input.SourceModified,
		input.SourceSize,
	).Scan(&pageCount)

	if err != nil {
		return err
	}

	for _, issue := range input.Issues {
		if issue.PageStart != nil &&
			(pageCount <= 0 || *issue.PageStart > pageCount) {
			return fmt.Errorf("unverified page boundary")
		}
	}

	_, err = tx.Exec(`
INSERT INTO collected_editions (
    book_id, source, reference,
    source_modified, source_size
)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(book_id) DO UPDATE SET
    source = excluded.source,
    reference = excluded.reference,
    source_modified = excluded.source_modified,
    source_size = excluded.source_size,
    updated_at = unixepoch()
`, input.BookID,
		strings.TrimSpace(input.Source),
		strings.TrimSpace(input.Reference),
		input.SourceModified,
		input.SourceSize,
	)

	if err != nil {
		return err
	}

	if _, err := tx.Exec(`
DELETE FROM collected_edition_issues
WHERE book_id = ?
`, input.BookID); err != nil {
		return err
	}

	statement, err := tx.Prepare(`
INSERT INTO collected_edition_issues (
    book_id, position, match_key,
    reference_json, page_start
)
VALUES (?, ?, ?, ?, ?)
`)

	if err != nil {
		return err
	}

	defer statement.Close()

	for position, issue := range input.Issues {
		encoded, err := json.Marshal(issue.Comic)
		if err != nil {
			return err
		}

		_, err = statement.Exec(
			input.BookID,
			position+1,
			chronologyCandidateKey(
				issue.Comic.Series,
				issue.Comic.Number,
			),
			string(encoded),
			issue.PageStart,
		)

		if err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`UPDATE cover_matches SET contents = NULL WHERE book_id = ? AND contents = ?`,
		input.BookID, noOriginals); err != nil {
		return err
	}

	if err := refreshBookUniverse(tx, input.BookID); err != nil {
		return err
	}

	return tx.Commit()
}

// ForgetCollectedEdition removes the stored originals of a book if
// they came from source and differ from current, so that a new
// reading replaces an earlier, wrong one. It reports whether they
// were removed. Originals from other sources stay, as do those whose
// pages were set by hand.
func ForgetCollectedEdition(
	ctx context.Context,
	db *sql.DB,
	bookID, source string,
	current []CollectedIssue,
) (bool, error) {
	rows, err := db.QueryContext(ctx, `
SELECT i.reference_json
FROM collected_editions e
JOIN collected_edition_issues i ON i.book_id = e.book_id
WHERE e.book_id = ? AND e.source = ?
  AND NOT EXISTS (
      SELECT 1 FROM collected_issue_locations l
      WHERE l.book_id = e.book_id AND l.evidence = 'manual'
  )
ORDER BY i.position
`, bookID, source)
	if err != nil {
		return false, err
	}

	var stored []string

	for rows.Next() {
		var reference string
		if err := rows.Scan(&reference); err != nil {
			rows.Close()
			return false, err
		}

		stored = append(stored, reference)
	}

	rows.Close()

	if err := rows.Err(); err != nil || len(stored) == 0 {
		return false, err
	}

	if len(stored) == len(current) {
		same := true

		for i, issue := range current {
			encoded, err := json.Marshal(issue.Comic)
			if err != nil {
				return false, err
			}

			same = same && string(encoded) == stored[i]
		}

		if same {
			return false, nil
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`DELETE FROM collected_editions WHERE book_id = ? AND source = ?`, bookID, source); err != nil {
		return false, err
	}

	if err := refreshBookUniverse(tx, bookID); err != nil {
		return false, err
	}

	return true, tx.Commit()
}
