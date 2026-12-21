package database

import (
	"context"
	"database/sql"
)

// CoverMatch records the catalog issue whose published cover
// equals the first page of a local archive. IssueID is zero
// when no candidate matched.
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

	return err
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
SELECT b.id, b.relative_path, b.modified, b.size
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
    publisher, language, start_year, year, distance
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, m.BookID, m.Modified, m.Size, m.Version, m.IssueID, m.Series, m.Number,
		m.Publisher, m.Language, m.StartYear, m.Year, m.Distance,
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
