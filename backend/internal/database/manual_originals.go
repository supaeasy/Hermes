package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
)

// ManualContents marks original issues that an administrator entered.
// Automatic lookups never replace them.
const ManualContents = "Entered by hand"

// noOriginals in cover_matches.contents marks a comic that contains no
// US issues, as an administrator found or its series is known for.
const noOriginals = "none"

// ContentsSource returns where the original issues of a comic come
// from, or "" if it has none.
func ContentsSource(ctx context.Context, db *sql.DB, bookID string) (string, error) {
	var source string

	err := db.QueryRowContext(ctx,
		`SELECT source FROM collected_editions WHERE book_id = ?`, bookID).Scan(&source)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	return source, err
}

// ComicContents are the original issues inside a numbered comic.
type ComicContents struct {
	Number int
	Issues []ComicReference
}

// NeighbourContents returns the known contents of the other comics in
// the series of a comic.
func NeighbourContents(ctx context.Context, db *sql.DB, bookID string) ([]ComicContents, error) {
	rows, err := db.QueryContext(ctx, `
SELECT o.book_id, o.number, i.reference_json
FROM cover_matches c
JOIN cover_matches o ON o.series = c.series AND o.publisher = c.publisher
    AND o.language = c.language AND o.start_year IS c.start_year
    AND o.issue_id > 0 AND o.issue_id != c.issue_id
JOIN books b ON b.id = o.book_id AND b.available = 1
JOIN collected_edition_issues i ON i.book_id = o.book_id
WHERE c.book_id = ? AND c.issue_id > 0
ORDER BY o.number, o.book_id, i.position
`, bookID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var result []ComicContents
	books := make(map[int]string)

	for rows.Next() {
		var book, text, encoded string
		if err := rows.Scan(&book, &text, &encoded); err != nil {
			return nil, err
		}

		number, err := strconv.Atoi(text)
		if err != nil {
			continue
		}

		// Of several files of an issue one is enough.
		if known, found := books[number]; !found {
			books[number] = book
			result = append(result, ComicContents{Number: number})
		} else if known != book {
			continue
		}

		var issue ComicReference
		if err := json.Unmarshal([]byte(encoded), &issue); err != nil {
			return nil, err
		}

		last := &result[len(result)-1]
		last.Issues = append(last.Issues, issue)
	}

	return result, rows.Err()
}

// HasNoOriginals tells whether a comic is known to contain no US issues.
func HasNoOriginals(ctx context.Context, db *sql.DB, bookID string) (bool, error) {
	var none bool

	err := db.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM cover_matches WHERE book_id = ? AND contents = ?)`,
		bookID, noOriginals).Scan(&none)

	return none, err
}

// SetNoOriginals stores that a comic without linked originals contains
// no US issues. It reports false if the comic has some or was not
// recognised.
func SetNoOriginals(ctx context.Context, db *sql.DB, bookID string) (bool, error) {
	result, err := db.ExecContext(ctx, `
UPDATE cover_matches SET contents = ?
WHERE book_id = ? AND NOT EXISTS (SELECT 1 FROM collected_editions WHERE book_id = ?)
`, noOriginals, bookID, bookID)
	if err != nil {
		return false, err
	}

	changed, err := result.RowsAffected()

	return changed > 0, err
}

// RestoreAutomaticContents removes what was entered by hand and
// lets the comic be read again.
func RestoreAutomaticContents(ctx context.Context, db *sql.DB, bookID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	result, err := tx.ExecContext(ctx,
		`DELETE FROM collected_editions WHERE book_id = ? AND source = ?`, bookID, ManualContents)
	if err != nil {
		return err
	}

	removed, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if removed == 0 {
		// Nothing else but the mark is stored then.
		if _, err := tx.ExecContext(ctx,
			`UPDATE cover_matches SET contents = NULL WHERE book_id = ? AND contents = ?`,
			bookID, noOriginals); err != nil {
			return err
		}

		return tx.Commit()
	}

	for _, query := range []string{
		`UPDATE cover_matches SET contents = NULL WHERE book_id = ?`,
		`DELETE FROM book_details WHERE book_id = ?`,
	} {
		if _, err := tx.ExecContext(ctx, query, bookID); err != nil {
			return err
		}
	}

	if err := refreshBookUniverse(tx, bookID); err != nil {
		return err
	}

	return tx.Commit()
}
