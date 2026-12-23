package database

import "database/sql"

// ContinueReadingBook combines book metadata with saved reading position, completion flag and last-read Unix timestamp.
type ContinueReadingBook struct {
	BookRecord
	CurrentPage int   `json:"currentPage"`
	Completed   bool  `json:"completed"`
	LastRead    int64 `json:"lastRead"`
}

// ContinueReading returns available, incomplete books with known page counts, newest progress first. Limit defaults to 12 and is capped at 100; returns query or scan errors.
func ContinueReadingForUser(userID string,
	db *sql.DB,
	limit int,
) ([]ContinueReadingBook, error) {

	if limit < 1 {
		limit = 12
	}

	if limit > 100 {
		limit = 100
	}

	result := make([]ContinueReadingBook, 0)

	arcs, err := loadStoryArcs(db)
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`
SELECT
b.id,
`+bookDisplayTitle("b")+` AS display_title,
b.path,
b.relative_path,
b.format,
b.size,
b.modified,
b.page_count,
p.current_page,
p.completed,
p.updated_at
FROM `+progressSource(userID)+` p
JOIN books b ON b.id = p.book_id
WHERE b.available = 1
AND p.completed = 0
AND b.page_count > 0
AND b.id NOT IN `+hiddenVersions(progressSource(userID))+`
ORDER BY p.updated_at DESC, b.id
LIMIT ?
`, limit)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var book ContinueReadingBook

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
			&book.LastRead,
		)

		if err != nil {
			return nil, err
		}

		book.StoryArcs = arcs.books[book.ID]
		result = append(result, book)
	}

	return result, rows.Err()
}
func ContinueReading(db *sql.DB, limit int) ([]ContinueReadingBook, error) {
	return ContinueReadingForUser("", db, limit)
}
