package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"hermes/internal/scanner"
)

// Folders that organizing creates in the library root. Everything
// else in the root is the inbox.
const (
	OrganizedFolder = "Library"
	ProcessedFolder = scanner.ProcessedFolder
)

// OrganizeCandidate is an identified comic in the inbox.
type OrganizeCandidate struct {
	BookRecord
	Series    string
	Number    string
	Publisher string
	StartYear *int
	Year      *int
	// Title is the display title, used for collections and comics
	// without a number in an own series.
	Title string
	// Own is true for a series entered by an administrator.
	Own bool
	// Original is the first original issue inside a collection.
	Original *ComicReference
}

// NextOrganizeCandidate returns the first identified comic of the
// library after the relative path after, in the inbox or the Library
// folder, that want accepts and whose extraction is finished. Comics
// recognized only by their file name are left out.
func NextOrganizeCandidate(
	ctx context.Context,
	db *sql.DB,
	libraryID string,
	parserVersion int,
	after string,
	want func(OrganizeCandidate) bool,
) (OrganizeCandidate, error) {
	rows, err := db.QueryContext(ctx, `
SELECT b.id, b.path, b.relative_path, b.format, b.size, b.modified,
    COALESCE(NULLIF(TRIM(o.series), ''), s.name, ''),
    COALESCE(NULLIF(TRIM(o.number), ''), m.number, ''),
    COALESCE(NULLIF(TRIM(o.publisher), ''), NULLIF(s.publisher, ''), m.publisher, ''),
    s.start_year, COALESCE(o.year, m.year), `+bookDisplayTitle("b")+`,
    COALESCE(c.reason = 'own', 0),
    (SELECT reference_json FROM collected_edition_issues ci
     WHERE ci.book_id = b.id ORDER BY ci.position LIMIT 1)
FROM books b
JOIN book_metadata m ON m.book_id = b.id
    AND m.source_modified = b.modified AND m.source_size = b.size
LEFT JOIN book_metadata_overrides o ON o.book_id = b.id
LEFT JOIN series_books sb ON sb.book_id = b.id
    AND sb.source_modified = b.modified AND sb.source_size = b.size
LEFT JOIN series s ON s.id = sb.series_id
LEFT JOIN cover_matches c ON c.book_id = b.id
    AND c.modified = b.modified AND c.size = b.size
WHERE b.available = 1 AND b.library_id = ? AND b.relative_path > ?
  AND substr(b.relative_path, 1, length(?) + 1) != ? || '/'
  AND EXISTS (
      SELECT 1 FROM metadata_jobs j
      WHERE j.book_id = b.id AND j.modified = b.modified AND j.size = b.size
        AND j.parser_version = ? AND j.status = 'completed')
  AND ((s.id IS NOT NULL AND (c.issue_id > 0 OR c.reason = 'own' OR m.source = 'comicinfo'))
      OR NULLIF(TRIM(o.series), '') IS NOT NULL
      OR (c.reason = 'range' AND EXISTS (
          SELECT 1 FROM collected_editions e WHERE e.book_id = b.id
            AND e.source_modified = b.modified AND e.source_size = b.size)))
ORDER BY b.relative_path
`, libraryID, after, ProcessedFolder, ProcessedFolder, parserVersion,
	)

	if err != nil {
		return OrganizeCandidate{}, err
	}

	defer rows.Close()

	for rows.Next() {
		var c OrganizeCandidate
		var original sql.NullString

		if err := rows.Scan(
			&c.ID, &c.Path, &c.RelativePath, &c.Format, &c.Size, &c.Modified,
			&c.Series, &c.Number, &c.Publisher, &c.StartYear, &c.Year,
			&c.Title, &c.Own, &original,
		); err != nil {
			return c, err
		}

		if original.Valid {
			c.Original = new(ComicReference)
			if err := json.Unmarshal([]byte(original.String), c.Original); err != nil {
				return c, err
			}
		}

		if want(c) {
			return c, nil
		}
	}

	if err := rows.Err(); err != nil {
		return OrganizeCandidate{}, err
	}

	return OrganizeCandidate{}, sql.ErrNoRows
}

// WithScanLock keeps library scans from running while files move.
func WithScanLock(action func() error) error {
	scanMutex.Lock()
	defer scanMutex.Unlock()

	return action()
}

// BookExists reports whether a book with this ID is known, and whether
// it is available. A deleted comic stays known.
func BookExists(ctx context.Context, db *sql.DB, id string) (known, available bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT available FROM books WHERE id = ?`, id).Scan(&available)

	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}

	return err == nil, available, err
}

// MoveBook gives a book the identity of its new location. Everything
// stored for the book, such as reading progress, recognition and
// manual corrections, moves along. Its metadata is read again.
func MoveBook(
	ctx context.Context,
	db *sql.DB,
	oldID, newID, path, relativePath, title string,
) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	// The books row moves first, as checks on other tables look it
	// up; their references follow before the commit.
	if _, err := tx.ExecContext(ctx, `PRAGMA defer_foreign_keys = ON`); err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `
SELECT t.name FROM sqlite_master t
WHERE t.type = 'table' AND EXISTS (
    SELECT 1 FROM pragma_table_info(t.name) WHERE name = 'book_id')
`)
	if err != nil {
		return err
	}

	var tables []string

	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			rows.Close()
			return err
		}

		tables = append(tables, table)
	}

	rows.Close()

	if err := rows.Err(); err != nil {
		return err
	}

	result, err := tx.ExecContext(ctx, `
UPDATE books
SET id = ?, path = ?, relative_path = ?, title = ?, updated_at = unixepoch()
WHERE id = ?
`, newID, path, relativePath, title, oldID)
	if err != nil {
		return err
	}

	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return fmt.Errorf("book %s not found: %v", oldID, err)
	}

	for _, table := range tables {
		if _, err := tx.ExecContext(ctx, fmt.Sprintf(
			`UPDATE %q SET book_id = ? WHERE book_id = ?`, table,
		), newID, oldID); err != nil {
			return fmt.Errorf("move %s: %w", table, err)
		}
	}

	// The folder of a comic is part of what extraction looks at.
	if _, err := tx.ExecContext(ctx, `
UPDATE metadata_jobs
SET status = 'pending', started_at = NULL, completed_at = NULL, updated_at = unixepoch()
WHERE book_id = ? AND status = 'completed'
`, newID); err != nil {
		return err
	}

	return tx.Commit()
}

// RetireBook hides a book whose file was a copy of the book kept. Its
// reading progress moves to the kept book unless that has its own, and so
// does the mark as a favourite.
func RetireBook(ctx context.Context, db *sql.DB, id, kept string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO user_reading_progress (user_id, book_id, current_page, completed, updated_at)
SELECT user_id, ?, current_page, completed, updated_at
FROM user_reading_progress WHERE book_id = ?
`, kept, id); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE OR IGNORE user_favourites SET book_id = ? WHERE book_id = ?`, kept, id); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE books SET available = 0, updated_at = unixepoch() WHERE id = ?`, id); err != nil {
		return err
	}

	return tx.Commit()
}

// SeriesCatalogIssues returns a catalog issue identified in a series,
// the normalized numbers of all its available comics and the catalog
// issues identified among them.
func SeriesCatalogIssues(ctx context.Context, db *sql.DB, seriesID string) (int64, map[string]bool, map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `
SELECT COALESCE(NULLIF(TRIM(o.number), ''), m.number, ''), COALESCE(c.issue_id, 0)
FROM series_books sb
JOIN books b ON b.id = sb.book_id AND b.available = 1
    AND sb.source_modified = b.modified AND sb.source_size = b.size
JOIN book_metadata m ON m.book_id = b.id
LEFT JOIN book_metadata_overrides o ON o.book_id = b.id
LEFT JOIN cover_matches c ON c.book_id = b.id
    AND c.modified = b.modified AND c.size = b.size
WHERE sb.series_id = ?
ORDER BY c.issue_id DESC
`, seriesID)
	if err != nil {
		return 0, nil, nil, err
	}

	defer rows.Close()

	var issue int64
	numbers := make(map[string]bool)
	issues := make(map[int64]bool)

	for rows.Next() {
		var number string
		var id int64

		if err := rows.Scan(&number, &id); err != nil {
			return 0, nil, nil, err
		}

		if number != "" {
			numbers[NormalizeIssueNumber(number)] = true
		}

		issues[id] = true

		if issue == 0 {
			issue = id
		}
	}

	if err := rows.Err(); err != nil {
		return 0, nil, nil, err
	}

	if issue == 0 {
		return 0, nil, nil, sql.ErrNoRows
	}

	return issue, numbers, issues, nil
}

// CollectedNumbers returns the normalized numbers of the issues of a
// series that available collections contain.
func CollectedNumbers(ctx context.Context, db *sql.DB, series string, startYear *int) (map[string]bool, error) {
	rows, err := db.QueryContext(ctx, `
SELECT json_extract(ci.reference_json, '$.number')
FROM collected_edition_issues ci
JOIN books b ON b.id = ci.book_id AND b.available = 1
WHERE json_extract(ci.reference_json, '$.series') = ? COLLATE NOCASE
  AND json_extract(ci.reference_json, '$.startYear') IS ?
`, series, startYear)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	numbers := make(map[string]bool)

	for rows.Next() {
		var number sql.NullString
		if err := rows.Scan(&number); err != nil {
			return nil, err
		}

		if number.String != "" {
			numbers[NormalizeIssueNumber(number.String)] = true
		}
	}

	return numbers, rows.Err()
}

// NormalizeIssueNumber compares "005", "5" and "[5]" as equal.
func NormalizeIssueNumber(number string) string {
	number = strings.ToLower(strings.Trim(strings.TrimSpace(number), "[]"))

	trimmed := strings.TrimLeft(number, "0")
	if trimmed == number {
		return number
	}

	if trimmed == "" || trimmed[0] < '0' || trimmed[0] > '9' {
		return "0" + trimmed
	}

	return trimmed
}
