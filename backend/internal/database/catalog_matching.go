package database

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// CatalogMatchSummary describes the current catalog matching
// snapshot without counting repeated reading positions.
type CatalogMatchSummary struct {
	Total     int  `json:"total"`
	Matched   int  `json:"matched"`
	Missing   int  `json:"missing"`
	Ambiguous int  `json:"ambiguous"`
	Uncertain int  `json:"uncertain"`
	Pending   bool `json:"pending"`
	Skipped   bool `json:"skipped"`
}

// migrateCatalogMatching creates independent local match
// storage and invalidation triggers for catalog identities.
func migrateCatalogMatching(db *sql.DB) error {
	tx, err := db.Begin()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	_, err = tx.Exec(`
CREATE TABLE IF NOT EXISTS catalog_matching_state (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    dirty INTEGER NOT NULL DEFAULT 1
        CHECK(dirty IN (0, 1)),
    checked_at INTEGER NOT NULL DEFAULT 0
);

INSERT OR IGNORE INTO catalog_matching_state (
    id, dirty
)
VALUES (1, 1);

CREATE TABLE IF NOT EXISTS catalog_comic_matches (
    comic_id INTEGER PRIMARY KEY,
    book_id TEXT,
    status TEXT NOT NULL CHECK(status IN (
        'matched', 'ambiguous', 'uncertain'
    )),
    evidence TEXT NOT NULL DEFAULT '',
    candidate_count INTEGER NOT NULL DEFAULT 0,

    FOREIGN KEY(comic_id)
        REFERENCES catalog_comics(id)
        ON DELETE CASCADE,

    FOREIGN KEY(book_id)
        REFERENCES books(id)
        ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_catalog_matches_book
ON catalog_comic_matches(book_id)
WHERE book_id IS NOT NULL;
`)

	if err != nil {
		return err
	}

	// Catalog matching depends on the same effective metadata
	// and series membership as the existing comic matcher.
	tables := []string{
		"catalog_comics",
		"catalog_reading_entries",
		"book_metadata",
		"book_metadata_overrides",
		"book_series_context",
		"series_books",
		"series",
	}

	for _, table := range tables {
		for _, operation := range []string{
			"INSERT", "UPDATE", "DELETE",
		} {
			query := fmt.Sprintf(`
CREATE TRIGGER IF NOT EXISTS catalog_dirty_%s_%s
AFTER %s ON %s
BEGIN
    UPDATE catalog_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;
`, table, operation, operation, table)

			if _, err := tx.Exec(query); err != nil {
				return err
			}
		}
	}

	_, err = tx.Exec(`
CREATE TRIGGER IF NOT EXISTS catalog_dirty_book_update
AFTER UPDATE OF available, modified, size, format ON books
BEGIN
    UPDATE catalog_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;

CREATE TRIGGER IF NOT EXISTS catalog_dirty_book_delete
AFTER DELETE ON books
BEGIN
    UPDATE catalog_matching_state
    SET dirty = 1
    WHERE id = 1 AND dirty = 0;
END;

-- An update may settle comics that were uncertain so far.
UPDATE catalog_matching_state
SET dirty = 1
WHERE EXISTS (
    SELECT 1 FROM catalog_comic_matches
    WHERE status = 'uncertain' AND evidence = ''
);

UPDATE chronology_matching_state
SET dirty = 1
WHERE EXISTS (
    SELECT 1 FROM chronology_match_results
    WHERE status = 'uncertain'
);
`)

	if err != nil {
		return err
	}

	return tx.Commit()
}

// catalogMatchReference reuses conservative CBL matching.
// External identifiers alone never establish local ownership.
func catalogMatchReference(
	reference ComicReference,
	candidates []ComicMatchCandidate,
) (ComicMatchResult, string) {
	return matchCBLComic(reference, candidates)
}

// catalogMatchSummary reads matching statistics using the
// current transaction. Dirty snapshots are not exposed as
// current ownership information.
func catalogMatchSummary(
	tx *sql.Tx,
) (CatalogMatchSummary, error) {
	var result CatalogMatchSummary

	err := tx.QueryRow(`
SELECT dirty
FROM catalog_matching_state
WHERE id = 1
`).Scan(&result.Pending)

	if err != nil {
		return result, err
	}

	err = tx.QueryRow(`
SELECT COUNT(*) FROM catalog_comics
`).Scan(&result.Total)

	if err != nil || result.Pending {
		return result, err
	}

	err = tx.QueryRow(`
SELECT
    COALESCE(SUM(CASE WHEN status = 'matched'
        AND book_id IS NOT NULL THEN 1 ELSE 0 END), 0),
    COALESCE(SUM(CASE WHEN status = 'ambiguous'
        THEN 1 ELSE 0 END), 0),
    COALESCE(SUM(CASE WHEN status = 'uncertain'
        THEN 1 ELSE 0 END), 0)
FROM catalog_comic_matches
`).Scan(
		&result.Matched,
		&result.Ambiguous,
		&result.Uncertain,
	)

	if err != nil {
		return result, err
	}

	result.Missing = result.Total -
		result.Matched -
		result.Ambiguous -
		result.Uncertain

	return result, nil
}

// GetCatalogMatchSummary returns current matching statistics
// without initiating catalog reconciliation.
func GetCatalogMatchSummary(
	db *sql.DB,
) (CatalogMatchSummary, error) {
	tx, err := db.Begin()

	if err != nil {
		return CatalogMatchSummary{}, err
	}

	defer tx.Rollback()

	result, err := catalogMatchSummary(tx)

	if err != nil {
		return result, err
	}

	return result, tx.Commit()
}

// ReconcileCatalogMatches resolves external references
// against current local comic identities.
//
// Only matched, ambiguous and uncertain identities require
// persistent match rows. Missing identities remain implicit.
//
// This operation does not open source comic archives.
func ReconcileCatalogMatches(
	db *sql.DB,
) (CatalogMatchSummary, error) {
	var result CatalogMatchSummary

	tx, err := db.Begin()

	if err != nil {
		return result, err
	}

	defer tx.Rollback()

	var dirty bool

	err = tx.QueryRow(`
SELECT dirty
FROM catalog_matching_state
WHERE id = 1
`).Scan(&dirty)

	if err != nil {
		return result, err
	}

	if !dirty {
		result, err = catalogMatchSummary(tx)

		if err != nil {
			return result, err
		}

		result.Skipped = true

		return result, tx.Commit()
	}

	candidates, err := loadComicMatchCandidates(tx)

	if err != nil {
		return result, err
	}

	index := indexChronologyCandidates(candidates)

	collected, err := loadCollectedMatchIndex(tx)
	if err != nil {
		return result, err
	}

	// Include contained issue keys in indexed catalog discovery.
	for key := range collected {
		if _, exists := index[key]; !exists {
			index[key] = nil
		}
	}

	_, err = tx.Exec("DELETE FROM catalog_comic_matches")

	if err != nil {
		return result, err
	}

	// Store matching candidates in a temporary table so
	// SQLite retrieves only relevant indexed identities.
	_, err = tx.Exec(`
CREATE TEMP TABLE IF NOT EXISTS catalog_candidate_keys (
    match_key TEXT PRIMARY KEY
) WITHOUT ROWID;

DELETE FROM catalog_candidate_keys;
`)

	if err != nil {
		return result, err
	}

	keyStatement, err := tx.Prepare(`
INSERT INTO catalog_candidate_keys(match_key)
VALUES (?)
`)

	if err != nil {
		return result, err
	}

	for key := range index {
		if _, err := keyStatement.Exec(key); err != nil {
			keyStatement.Close()
			return result, err
		}
	}

	if err := keyStatement.Close(); err != nil {
		return result, err
	}

	// Preserve unnumbered identities as uncertain rather
	// than assuming they are definitely absent.
	_, err = tx.Exec(`
INSERT INTO catalog_comic_matches (
    comic_id, status, evidence
)
SELECT id, 'uncertain', 'unnumbered_source_reference'
FROM catalog_comics
WHERE issue_number = '';
`)

	if err != nil {
		return result, err
	}

	rows, err := tx.Query(`
SELECT c.id, c.match_key, c.reference_json
FROM catalog_candidate_keys k
JOIN catalog_comics c ON c.match_key = k.match_key
WHERE c.issue_number <> ''
ORDER BY c.id
`)

	if err != nil {
		return result, err
	}

	type pendingMatch struct {
		comicID        int64
		bookID         string
		status         string
		evidence       string
		candidateCount int
	}

	matches := make([]pendingMatch, 0)

	for rows.Next() {
		var id int64
		var key, encoded string

		if err := rows.Scan(
			&id, &key, &encoded,
		); err != nil {
			rows.Close()
			return result, err
		}

		var reference ComicReference

		if err := json.Unmarshal(
			[]byte(encoded), &reference,
		); err != nil {
			rows.Close()
			return result, err
		}

		match, evidence := matchWithCollectedEditions(
			reference,
			index[key],
			collected[key],
			true,
		)

		if match.Status == "missing" {
			continue
		}

		matches = append(matches, pendingMatch{
			comicID:        id,
			bookID:         match.BookID,
			status:         match.Status,
			evidence:       evidence,
			candidateCount: len(match.Candidates),
		})
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return result, err
	}

	if err := rows.Close(); err != nil {
		return result, err
	}

	statement, err := tx.Prepare(`
INSERT INTO catalog_comic_matches (
    comic_id, book_id, status,
    evidence, candidate_count
)
VALUES (?, ?, ?, ?, ?)
`)

	if err != nil {
		return result, err
	}

	defer statement.Close()

	for _, item := range matches {
		var bookID any

		if item.status == "matched" {
			bookID = item.bookID
		}

		_, err := statement.Exec(
			item.comicID,
			bookID,
			item.status,
			item.evidence,
			item.candidateCount,
		)

		if err != nil {
			return result, err
		}
	}

	_, err = tx.Exec(`
DROP TABLE catalog_candidate_keys;

UPDATE catalog_matching_state
SET dirty = 0, checked_at = unixepoch()
WHERE id = 1;
`)

	if err != nil {
		return result, err
	}

	result, err = catalogMatchSummary(tx)

	if err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return CatalogMatchSummary{}, err
	}

	return result, nil
}
