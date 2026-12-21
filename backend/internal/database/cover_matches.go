package database

import (
	"context"
	"database/sql"
)

// CoverMatch records the catalog issue whose published cover
// equals the first page of a local archive. IssueID is zero
// when no candidate matched; Reason then says why.
type CoverMatch struct {
	BookID    string
	Modified  int64
	Size      int64
	Version   string
	IssueID   int64
	Series    string
	Number    string
	Publisher string
	Language  string
	StartYear *int
	Year      *int
	Distance  int
	Reason    string
}

func migrateCoverMatches(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS cover_matches (
    book_id TEXT PRIMARY KEY,
    modified INTEGER NOT NULL,
    size INTEGER NOT NULL,
    version TEXT NOT NULL,
    issue_id INTEGER NOT NULL,
    series TEXT NOT NULL,
    number TEXT NOT NULL,
    publisher TEXT NOT NULL,
    language TEXT NOT NULL,
    start_year INTEGER,
    year INTEGER,
    distance INTEGER NOT NULL,
    checked_at INTEGER NOT NULL DEFAULT (unixepoch()),

    FOREIGN KEY(book_id) REFERENCES books(id)
        ON DELETE CASCADE
)`)

	if err != nil {
		return err
	}

	var hasReason bool

	if err := db.QueryRow(`
SELECT COUNT(*) FROM pragma_table_info('cover_matches')
WHERE name = 'reason'
`).Scan(&hasReason); err != nil || hasReason {
		return err
	}

	_, err = db.Exec(`
ALTER TABLE cover_matches ADD COLUMN reason TEXT NOT NULL DEFAULT ''`)

	return err
}

// coverMatchBooks selects the comics recognition is responsible
// for, joined with their current result. Takes the version.
const coverMatchBooks = `
FROM books b
JOIN libraries l ON l.id = b.library_id
JOIN book_metadata m ON m.book_id = b.id
    AND m.source_modified = b.modified
    AND m.source_size = b.size
LEFT JOIN cover_matches c ON c.book_id = b.id
    AND c.modified = b.modified
    AND c.size = b.size
    AND (c.issue_id > 0 OR c.version = ?)
WHERE b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr')
  AND m.source = 'filename'
`

// CoverMatchStats counts recognition results.
type CoverMatchStats struct {
	Total     int `json:"total"`
	Matched   int `json:"matched"`
	Unmatched int `json:"unmatched"`
	Pending   int `json:"pending"`
}

// GetCoverMatchStats counts results of the current version.
func GetCoverMatchStats(db *sql.DB, version string) (CoverMatchStats, error) {
	var s CoverMatchStats

	err := db.QueryRow(`
SELECT COUNT(*), COALESCE(SUM(c.issue_id > 0), 0),
    COALESCE(SUM(c.issue_id = 0), 0)`+coverMatchBooks,
		version,
	).Scan(&s.Total, &s.Matched, &s.Unmatched)

	s.Pending = s.Total - s.Matched - s.Unmatched

	return s, err
}

// CoverMatchEntry describes one result for administrators.
type CoverMatchEntry struct {
	BookID    string `json:"bookId"`
	File      string `json:"file"`
	Series    string `json:"series"`
	Number    string `json:"number"`
	Publisher string `json:"publisher"`
	StartYear *int   `json:"startYear"`
	Distance  int    `json:"distance"`
	Reason    string `json:"reason"`
}

// ListCoverMatches returns matches, least certain first, or the
// comics that were not identified.
func ListCoverMatches(db *sql.DB, version string, matched bool) ([]CoverMatchEntry, error) {
	rows, err := db.Query(`
SELECT b.id, b.relative_path, c.series, c.number,
    c.publisher, c.start_year, c.distance, c.reason`+coverMatchBooks+`
  AND (c.issue_id > 0) = ?
ORDER BY CASE WHEN c.issue_id > 0 THEN -c.distance END, b.relative_path
LIMIT 1000
`, version, matched)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]CoverMatchEntry, 0)

	for rows.Next() {
		var e CoverMatchEntry

		if err := rows.Scan(
			&e.BookID, &e.File, &e.Series, &e.Number,
			&e.Publisher, &e.StartYear, &e.Distance, &e.Reason,
		); err != nil {
			return nil, err
		}

		result = append(result, e)
	}

	return result, rows.Err()
}

// RetryCoverMatches forgets unsuccessful results.
func RetryCoverMatches(db *sql.DB) (int64, error) {
	result, err := db.Exec(`DELETE FROM cover_matches WHERE issue_id = 0`)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// GetCoverMatch returns the match for the current archive
// contents, or sql.ErrNoRows when there is none.
func GetCoverMatch(db *sql.DB, book BookRecord) (CoverMatch, error) {
	m := CoverMatch{BookID: book.ID, Modified: book.Modified, Size: book.Size}

	err := db.QueryRow(`
SELECT version, issue_id, series, number, publisher,
    language, start_year, year, distance
FROM cover_matches
WHERE book_id = ? AND modified = ? AND size = ? AND issue_id > 0
`, book.ID, book.Modified, book.Size).Scan(
		&m.Version, &m.IssueID, &m.Series, &m.Number, &m.Publisher,
		&m.Language, &m.StartYear, &m.Year, &m.Distance,
	)

	return m, err
}

// NextBookForCoverMatch returns the next comic after the given
// path that has no embedded metadata and was not checked with
// this version. Successful matches are never repeated.
func NextBookForCoverMatch(
	ctx context.Context,
	db *sql.DB,
	version, after string,
) (BookRecord, error) {
	var book BookRecord

	err := db.QueryRowContext(ctx, `
SELECT b.id, b.relative_path, b.modified, b.size`+coverMatchBooks+`
  AND c.book_id IS NULL
  AND b.relative_path > ?
ORDER BY b.relative_path
LIMIT 1
`, version, after).Scan(
		&book.ID, &book.RelativePath, &book.Modified, &book.Size,
	)

	return book, err
}

// SaveCoverMatch stores a result. A match also reopens the
// metadata job so the normal extraction applies it.
func SaveCoverMatch(ctx context.Context, db *sql.DB, m CoverMatch) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.Exec(`
INSERT OR REPLACE INTO cover_matches (
    book_id, modified, size, version, issue_id, series, number,
    publisher, language, start_year, year, distance, reason
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, m.BookID, m.Modified, m.Size, m.Version, m.IssueID, m.Series, m.Number,
		m.Publisher, m.Language, m.StartYear, m.Year, m.Distance, m.Reason,
	); err != nil {
		return err
	}

	if m.IssueID > 0 {
		if _, err := tx.Exec(`
UPDATE metadata_jobs
SET status = 'pending', started_at = NULL,
    completed_at = NULL, updated_at = unixepoch()
WHERE book_id = ? AND modified = ? AND size = ? AND status = 'completed'
`, m.BookID, m.Modified, m.Size); err != nil {
			return err
		}
	}

	return tx.Commit()
}
