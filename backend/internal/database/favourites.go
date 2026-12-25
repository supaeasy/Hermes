package database

import "database/sql"

// favouriteBooks returns an SQL subquery of the books an account marked
// as favourites. All versions of an issue share the mark, as any of them
// can stand for the others in lists.
func favouriteBooks(userID string) string {
	own := `SELECT book_id FROM user_favourites WHERE user_id = ` + progressOwnerLiteral(userID)

	return `(` + own + `
UNION SELECT book_id FROM (
    SELECT book_id, MAX(book_id IN (` + own + `)) OVER (PARTITION BY version_key) AS marked
    FROM ` + bookVersions(anyProgress) + `
) WHERE marked = 1)`
}

// SetFavouriteForUser marks an available book as a favourite of an
// account, or removes the mark from all versions of its issue.
func SetFavouriteForUser(userID string, db *sql.DB, bookID string, favourite bool) error {
	if favourite {
		_, err := db.Exec(`INSERT OR IGNORE INTO user_favourites (user_id, book_id) VALUES (?, ?)`, userID, bookID)
		return err
	}

	_, err := db.Exec(`DELETE FROM user_favourites
WHERE user_id = ? AND (book_id = ? OR book_id IN `+sameVersions()+`)`, userID, bookID, bookID)

	return err
}
