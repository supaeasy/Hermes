package database

import (
	"context"
	"database/sql"
	"fmt"
)

// IssueLocationDetectorVersion identifies the current
// automatic issue boundary detection algorithm.
const IssueLocationDetectorVersion = 1

// CollectedIssueLocation stores an original issue location
// independently of collection artwork and reading progress.
//
// Reader indexes are one-based. CoverPage is optional.
type CollectedIssueLocation struct {
	Position  int    `json:"position"`
	PageStart int    `json:"pageStart"`
	CoverPage *int   `json:"coverPage"`
	Evidence  string `json:"evidence"`
}

// CollectedLocationSnapshot describes the collection identity
// and issue references inspected by a boundary detector.
type CollectedLocationSnapshot struct {
	BookID         string
	SourceModified int64
	SourceSize     int64
	References     []string
}

// validLocationEvidence accepts only known automatic sources.
func validLocationEvidence(value string) bool {
	switch value {
	case "explicit_issue_folder",
		"comicinfo_issue_bookmark",
		"corroborated_issue_boundary":
		return true
	default:
		return false
	}
}

// SaveCollectedIssueLocations atomically publishes detected
// locations for an unchanged collection.
//
// Existing manual locations are protected. Empty successful
// scans are recorded to avoid repeatedly inspecting archives
// without usable issue boundary evidence.
func SaveCollectedIssueLocations(
	ctx context.Context,
	db *sql.DB,
	snapshot CollectedLocationSnapshot,
	locations []CollectedIssueLocation,
) error {
	if snapshot.BookID == "" ||
		snapshot.SourceSize <= 0 ||
		len(snapshot.References) == 0 ||
		len(snapshot.References) > 2000 {
		return fmt.Errorf("invalid collection snapshot")
	}

	tx, err := db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	var pageCount int

	err = tx.QueryRowContext(ctx, `
SELECT b.page_count
FROM books b
JOIN collected_editions ce ON ce.book_id = b.id
JOIN libraries l ON l.id = b.library_id
WHERE b.id = ?
  AND b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.modified = ?
  AND b.size = ?
  AND ce.source_modified = b.modified
  AND ce.source_size = b.size
`, snapshot.BookID,
		snapshot.SourceModified,
		snapshot.SourceSize,
	).Scan(&pageCount)

	if err != nil {
		return err
	}

	if pageCount < 1 {
		return fmt.Errorf("collection page count unavailable")
	}

	rows, err := tx.QueryContext(ctx, `
SELECT position, reference_json, page_start
FROM collected_edition_issues
WHERE book_id = ?
ORDER BY position
`, snapshot.BookID)

	if err != nil {
		return err
	}

	existing := make(map[int]int)
	index := 0

	for rows.Next() {
		var position int
		var reference string
		var page sql.NullInt64

		if err := rows.Scan(
			&position, &reference, &page,
		); err != nil {
			rows.Close()
			return err
		}

		if index >= len(snapshot.References) ||
			position != index+1 ||
			reference != snapshot.References[index] {
			rows.Close()
			return fmt.Errorf("collection contents changed")
		}

		if page.Valid {
			existing[position] = int(page.Int64)
		}

		index++
	}

	scanErr := rows.Err()
	rows.Close()

	if scanErr != nil {
		return scanErr
	}

	if index != len(snapshot.References) {
		return fmt.Errorf("collection contents changed")
	}

	// Protect legacy verified locations and current manual
	// evidence from being overwritten by automatic detection.
	manualRows, err := tx.QueryContext(ctx, `
SELECT position, page_start
FROM collected_issue_locations
WHERE book_id = ?
  AND source_modified = ?
  AND source_size = ?
  AND evidence = 'manual'
`, snapshot.BookID,
		snapshot.SourceModified,
		snapshot.SourceSize,
	)

	if err != nil {
		return err
	}

	manual := make(map[int]int)

	for manualRows.Next() {
		var position, page int

		if err := manualRows.Scan(
			&position, &page,
		); err != nil {
			manualRows.Close()
			return err
		}

		manual[position] = page
	}

	scanErr = manualRows.Err()
	manualRows.Close()

	if scanErr != nil {
		return scanErr
	}

	positions := make(map[int]bool)
	pageOwners := make(map[int]int)

	for position, page := range existing {
		pageOwners[page] = position
	}

	for position, page := range manual {
		pageOwners[page] = position
	}

	for _, location := range locations {
		if location.Position < 1 ||
			location.Position > index ||
			location.PageStart < 1 ||
			location.PageStart > pageCount ||
			!validLocationEvidence(location.Evidence) {
			return fmt.Errorf("invalid detected issue location")
		}

		if positions[location.Position] {
			return fmt.Errorf("duplicate issue position")
		}

		positions[location.Position] = true

		if location.CoverPage != nil &&
			(*location.CoverPage < location.PageStart ||
				*location.CoverPage > pageCount) {
			return fmt.Errorf("invalid detected cover location")
		}

		if page, found := existing[location.Position]; found &&
			page != location.PageStart {
			return fmt.Errorf("existing issue location conflict")
		}

		if page, found := manual[location.Position]; found &&
			page != location.PageStart {
			return fmt.Errorf("manual issue location conflict")
		}

		if owner, found := pageOwners[location.PageStart]; found &&
			owner != location.Position {
			return fmt.Errorf("duplicate issue start page")
		}

		pageOwners[location.PageStart] = location.Position
	}

	// Replace only automatically detected evidence.
	// Legacy page_start values remain untouched.
	if _, err := tx.ExecContext(ctx, `
DELETE FROM collected_issue_locations
WHERE book_id = ?
  AND evidence <> 'manual'
`, snapshot.BookID); err != nil {
		return err
	}

	for _, location := range locations {
		if _, protected := manual[location.Position]; protected {
			continue
		}

		_, err := tx.ExecContext(ctx, `
INSERT INTO collected_issue_locations (
    book_id,
    position,
    page_start,
    cover_page,
    evidence,
    source_modified,
    source_size
)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(book_id, position) DO NOTHING
`, snapshot.BookID,
			location.Position,
			location.PageStart,
			location.CoverPage,
			location.Evidence,
			snapshot.SourceModified,
			snapshot.SourceSize,
		)

		if err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO collected_location_scans (
    book_id,
    source_modified,
    source_size,
    detector_version
)
VALUES (?, ?, ?, ?)
ON CONFLICT(book_id) DO UPDATE SET
    source_modified = excluded.source_modified,
    source_size = excluded.source_size,
    detector_version = excluded.detector_version,
    checked_at = unixepoch()
`, snapshot.BookID,
		snapshot.SourceModified,
		snapshot.SourceSize,
		IssueLocationDetectorVersion,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}

// GetCollectedIssueLocations returns current issue locations.
//
// Stale archive fingerprints are excluded without modifying
// archives or existing collected-edition records.
func GetCollectedIssueLocations(
	ctx context.Context,
	db *sql.DB,
	bookID string,
) ([]CollectedIssueLocation, error) {
	rows, err := db.QueryContext(ctx, `
SELECT
    loc.position,
    loc.page_start,
    loc.cover_page,
    loc.evidence
FROM collected_issue_locations loc
JOIN collected_editions ce ON ce.book_id = loc.book_id
JOIN books b ON b.id = loc.book_id
JOIN libraries l ON l.id = b.library_id
WHERE loc.book_id = ?
  AND b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.modified = loc.source_modified
  AND b.size = loc.source_size
  AND b.modified = ce.source_modified
  AND b.size = ce.source_size
  AND loc.page_start <= b.page_count
  AND (
      loc.cover_page IS NULL
      OR loc.cover_page <= b.page_count
  )
ORDER BY loc.position
`, bookID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]CollectedIssueLocation, 0)

	for rows.Next() {
		var location CollectedIssueLocation

		if err := rows.Scan(
			&location.Position,
			&location.PageStart,
			&location.CoverPage,
			&location.Evidence,
		); err != nil {
			return nil, err
		}

		result = append(result, location)
	}

	return result, rows.Err()
}
