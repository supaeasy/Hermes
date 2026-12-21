package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// migrateBookDetails stores what the comic catalog says about
// identified comics until their metadata is extracted again.
func migrateBookDetails(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS book_details (
    book_id TEXT PRIMARY KEY REFERENCES books(id) ON DELETE CASCADE,
    modified INTEGER NOT NULL,
    size INTEGER NOT NULL,
    version TEXT NOT NULL,
    details TEXT NOT NULL
)`)

	return err
}

// NextBookForDetails returns a comic that was checked by cover
// recognition or has known contents but was not described with this
// version, and its catalog issue, if any.
func NextBookForDetails(
	ctx context.Context,
	db *sql.DB,
	version string,
) (BookRecord, int64, error) {
	var book BookRecord
	var issueID int64

	err := db.QueryRowContext(ctx, `
SELECT b.id, b.relative_path, b.modified, b.size, COALESCE(c.issue_id, 0)
FROM books b
JOIN libraries l ON l.id = b.library_id
JOIN book_metadata m ON m.book_id = b.id
    AND m.source_modified = b.modified AND m.source_size = b.size
LEFT JOIN cover_matches c ON c.book_id = b.id
    AND c.modified = b.modified AND c.size = b.size
LEFT JOIN book_details d ON d.book_id = b.id
    AND d.modified = b.modified AND d.size = b.size AND d.version = ?
WHERE b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND m.source = 'filename'
  AND d.book_id IS NULL
  AND (c.issue_id > 0 OR EXISTS (
      SELECT 1 FROM collected_editions e WHERE e.book_id = b.id
        AND e.source_modified = b.modified AND e.source_size = b.size
  ) OR (c.book_id IS NOT NULL AND NOT EXISTS (
      -- Unidentified comics come last and learn from their folder.
      SELECT 1 FROM books u
      JOIN libraries ul ON ul.id = u.library_id AND ul.type IN ('comics', 'mixed')
      JOIN book_metadata um ON um.book_id = u.id AND um.source = 'filename'
      LEFT JOIN cover_matches uc ON uc.book_id = u.id
      WHERE u.available = 1 AND uc.book_id IS NULL
  )))
ORDER BY b.relative_path
LIMIT 1
`, version).Scan(
		&book.ID, &book.RelativePath, &book.Modified, &book.Size, &issueID,
	)

	return book, issueID, err
}

// FolderLanguage returns the language of the identified comics in the
// folder of a comic if all of them share it.
func FolderLanguage(ctx context.Context, db *sql.DB, book BookRecord) (string, error) {
	folder := book.RelativePath[:strings.LastIndex(book.RelativePath, "/")+1]
	if folder == "" {
		return "", nil
	}

	var language string
	var count int

	err := db.QueryRowContext(ctx, `
SELECT COALESCE(MIN(c.language), ''), COUNT(DISTINCT c.language)
FROM cover_matches c
JOIN books b ON b.id = c.book_id
JOIN books s ON s.id = ? AND s.library_id = b.library_id
WHERE c.issue_id > 0 AND b.available = 1
  AND substr(b.relative_path, 1, length(?)) = ?
  AND instr(substr(b.relative_path, length(?) + 1), '/') = 0
`, book.ID, folder, folder, folder).Scan(&language, &count)

	if err != nil || count != 1 {
		return "", err
	}

	return language, nil
}

// ContainedIssues lists the original issues linked to a comic.
func ContainedIssues(ctx context.Context, db *sql.DB, bookID string) ([]ComicReference, error) {
	rows, err := db.QueryContext(ctx, `
SELECT reference_json FROM collected_edition_issues
WHERE book_id = ? ORDER BY position
`, bookID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var issues []ComicReference

	for rows.Next() {
		var encoded string
		var issue ComicReference

		if err := rows.Scan(&encoded); err != nil {
			return nil, err
		}

		if err := json.Unmarshal([]byte(encoded), &issue); err != nil {
			return nil, err
		}

		issues = append(issues, issue)
	}

	return issues, rows.Err()
}

// SaveBookDetails keeps the description of a comic and schedules
// its metadata for extraction.
func SaveBookDetails(
	ctx context.Context,
	db *sql.DB,
	book BookRecord,
	version string,
	details BookMetadata,
) error {
	encoded, err := json.Marshal(details)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.Exec(`
INSERT OR REPLACE INTO book_details (book_id, modified, size, version, details)
VALUES (?, ?, ?, ?, ?)
`, book.ID, book.Modified, book.Size, version, encoded); err != nil {
		return err
	}

	if err := requeueMetadata(tx, book.ID, book.Modified, book.Size); err != nil {
		return err
	}

	return tx.Commit()
}

// ForgetBookDetails lets a comic be described again, such as after
// its original issues became known.
func ForgetBookDetails(ctx context.Context, db *sql.DB, bookID string) error {
	_, err := db.ExecContext(ctx, `DELETE FROM book_details WHERE book_id = ?`, bookID)

	return err
}

// GetBookDetails returns the description of the current archive
// contents, or sql.ErrNoRows.
func GetBookDetails(db *sql.DB, book BookRecord) (BookMetadata, error) {
	var details BookMetadata
	var encoded string

	err := db.QueryRow(`
SELECT details FROM book_details
WHERE book_id = ? AND modified = ? AND size = ?
`, book.ID, book.Modified, book.Size).Scan(&encoded)

	if err != nil {
		return details, err
	}

	return details, json.Unmarshal([]byte(encoded), &details)
}

func requeueMetadata(tx *sql.Tx, bookID string, modified, size int64) error {
	_, err := tx.Exec(`
UPDATE metadata_jobs
SET status = 'pending', started_at = NULL,
    completed_at = NULL, updated_at = unixepoch()
WHERE book_id = ? AND modified = ? AND size = ? AND status = 'completed'
`, bookID, modified, size)

	return err
}
