package database

import (
	"context"
	"database/sql"
	"errors"
)

// ManualContents marks original issues that an administrator entered.
// Automatic lookups never replace them.
const ManualContents = "Entered by hand"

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

// RestoreAutomaticContents removes the issues entered by hand and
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

	if removed, err := result.RowsAffected(); err != nil || removed == 0 {
		return err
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
