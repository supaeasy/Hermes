package database

import "database/sql"

// RecentlyAdded returns available books in descending creation time with ID as a tie-breaker. Includes saved progress; limit defaults to 12 and is capped at 100.
func RecentlyAddedForUser(userID string, db *sql.DB, limit int) ([]BookRecord, error) {
	if limit < 1 {
		limit = 12
	}

	if limit > 100 {
		limit = 100
	}

	books := make([]BookRecord, 0)

	versions, err := versionCounts(db)
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`
SELECT id, `+bookDisplayTitle("books")+` AS display_title, path, relative_path,
       format, size, modified, page_count,
       COALESCE((SELECT current_page FROM `+progressSource(userID)+`
                 WHERE book_id = books.id), 0),
       COALESCE((SELECT completed FROM `+progressSource(userID)+`
                 WHERE book_id = books.id), 0)
FROM books
WHERE available = 1
  AND id NOT IN `+hiddenVersions(progressSource(userID))+`
ORDER BY created_at DESC, id
LIMIT ?
`, limit)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var book BookRecord

		err := rows.Scan(
			&book.ID,
			&book.Title,
			&book.Path,
			&book.RelativePath,
			&book.Format,
			&book.Size,
			&book.Modified,
			&book.PageCount,
			&book.CurrentPage,
			&book.Completed,
		)

		if err != nil {
			return nil, err
		}

		book.Versions = versions[book.ID]
		books = append(books, book)
	}

	return books, rows.Err()
}
