package database

import (
	"database/sql"
	"strings"
)

// BookRecord represents persisted book metadata and reading state. Absolute Path is excluded from JSON; zero page count means unknown and zero current page means no saved progress. Modified is Unix nanoseconds.
type BookRecord struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Path         string `json:"-"`
	RelativePath string `json:"relativePath"`
	Format       string `json:"format"`
	Size         int64  `json:"size"`
	Modified     int64  `json:"modified"`
	PageCount    int    `json:"pageCount"`
	CurrentPage  int    `json:"currentPage"`
	Completed    bool   `json:"completed"`
	// Versions counts the files of the same issue if there are several.
	Versions int `json:"versions,omitempty"`
	// Originals is "missing" for a translation or collection whose
	// original issues were not found, "pending" before the search.
	Originals string `json:"originals,omitempty"`
	// StoryArcs names the arcs the comic is part of.
	StoryArcs []string `json:"storyArcs,omitempty"`
	// Favourite tells whether the account marked the book.
	Favourite bool `json:"favourite,omitempty"`
	// SeriesID is only filled for a single requested book.
	SeriesID string `json:"seriesId,omitempty"`
}

// LibraryResult contains a page of book records, total matching count and applied pagination values.
type LibraryResult struct {
	Formats   []string     `json:"formats"`
	Languages []string     `json:"languages"`
	Books     []BookRecord `json:"books"`
	// OpenOriginals counts the books of the library without originals.
	OpenOriginals int `json:"openOriginals"`
	// WithoutSeries counts the books of the library that belong to no series.
	WithoutSeries int `json:"withoutSeries"`
	Total         int `json:"total"`
	Limit         int `json:"limit"`
	Offset        int `json:"offset"`
}

// ListBooks returns available books ordered by case-insensitive title and ID. Search is a title substring, format is optional, and the optional values select the reading status (unread, reading or completed), the library, the language (de or en), if "open", books without their original issues, if not empty, only favourites and, if "none", books without a series. Defaults to 100 rows, caps at 500 and clamps negative offsets.
func ListBooksForUser(userID string,
	db *sql.DB,
	search string,
	format string,
	limit int,
	offset int,
	status ...string,
) (LibraryResult, error) {

	if limit < 1 {
		limit = 100
	}

	if limit > 500 {
		limit = 500
	}

	if offset < 0 {
		offset = 0
	}

	result := LibraryResult{
		Books:  make([]BookRecord, 0),
		Limit:  limit,
		Offset: offset,
	}

	badges, err := loadBookBadges(db, userID)
	if err != nil {
		return result, err
	}

	// shortcut: filters see only the version that stands for the others,
	// relevant once versions of one issue differ in format.
	conditions := []string{"available = 1", "id NOT IN " + hiddenVersions(progressSource(userID))}
	args := make([]any, 0)

	// Restrict results to the selected library when provided.
	// An empty library ID preserves the global library view.
	if len(status) > 1 && strings.TrimSpace(status[1]) != "" {
		conditions = append(conditions, "library_id = ?")
		args = append(args, strings.TrimSpace(status[1]))
	}

	var libraryID string
	if len(status) > 1 {
		libraryID = strings.TrimSpace(status[1])
	}

	open := "id IN (SELECT b.id" + openOriginals + ")"
	single := "id NOT IN (SELECT b.id " + currentSeriesMembership + ")"

	if err := db.QueryRow(
		"SELECT COALESCE(SUM("+open+"), 0), COALESCE(SUM("+single+"), 0) FROM books WHERE "+
			strings.Join(conditions, " AND "), args...,
	).Scan(&result.OpenOriginals, &result.WithoutSeries); err != nil {
		return result, err
	}

	if len(status) > 3 && status[3] == "open" {
		conditions = append(conditions, open)
	}

	if len(status) > 5 && status[5] == "none" {
		conditions = append(conditions, single)
	}

	formats, formatErr := ListAvailableFormats(db, libraryID)
	if formatErr != nil {
		return result, formatErr
	}

	result.Formats = formats

	languages, err := ListAvailableLanguages(db, libraryID)
	if err != nil {
		return result, err
	}

	result.Languages = languages

	if len(status) > 2 && status[2] != "" {
		conditions = append(conditions, bookLanguage("books")+" = ?")
		args = append(args, status[2])
	}

	if len(status) > 4 && status[4] != "" {
		conditions = append(conditions, "id IN "+favouriteBooks(userID))
	}

	search = strings.TrimSpace(search)

	if search != "" {
		conditions = append(conditions, "(instr(lower(title), lower(?)) > 0 OR instr(lower("+bookDisplayTitle("books")+"), lower(?)) > 0)")
		args = append(args, search, search)
	}

	if format != "" {
		conditions = append(conditions, "format = ?")
		args = append(args, strings.ToLower(format))
	}

	progressJoin := " LEFT JOIN " + progressSource(userID) + " account_progress ON account_progress.book_id = books.id"
	countJoin := ""
	if len(status) > 0 {
		switch strings.ToLower(status[0]) {
		case "unread":
			conditions = append(conditions, "account_progress.book_id IS NULL")
			countJoin = progressJoin
		case "reading":
			conditions = append(conditions, "account_progress.completed = 0")
			countJoin = progressJoin
		case "completed":
			conditions = append(conditions, "account_progress.completed = 1")
			countJoin = progressJoin
		}
	}

	where := strings.Join(conditions, " AND ")

	err = db.QueryRow(
		"SELECT COUNT(*) FROM books"+countJoin+" WHERE "+where,
		args...,
	).Scan(&result.Total)

	if err != nil {
		return result, err
	}

	orderBy := "display_title COLLATE NOCASE, id"

	if search != "" {
		orderBy = `
CASE
    WHEN lower(display_title) = lower(?) THEN 0
    WHEN instr(lower(display_title), lower(?)) = 1 THEN 1
    WHEN instr(lower(' ' || display_title), lower(' ' || ?)) > 0 THEN 2
    WHEN instr(lower(display_title), lower(?)) > 0 THEN 3
    ELSE 4
END,
display_title COLLATE NOCASE,
id`
		args = append(args, search, search, search, search)
	}

	query := `
SELECT id, ` + bookDisplayTitle("books") + ` AS display_title, path, relative_path,
       format, size, modified, page_count,
       COALESCE(account_progress.current_page, 0),
       COALESCE(account_progress.completed, 0)
FROM books` + progressJoin + `
WHERE ` + where + `
ORDER BY ` + orderBy + `
LIMIT ? OFFSET ?
`

	args = append(args, limit, offset)

	rows, err := db.Query(query, args...)
	if err != nil {
		return result, err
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
			return result, err
		}

		badges.add(&book)
		result.Books = append(result.Books, book)
	}

	return result, rows.Err()
}

// GetBook returns one available book by ID with progress fields, or sql.ErrNoRows if absent or unavailable.
func GetBookForUser(userID string, db *sql.DB, id string) (BookRecord, error) {
	var book BookRecord

	err := db.QueryRow(`
SELECT id, `+bookDisplayTitle("books")+` AS display_title, path, relative_path,
       format, size, modified, page_count,
       COALESCE((SELECT current_page FROM `+progressSource(userID)+`
                 WHERE book_id = books.id), 0),
       COALESCE((SELECT completed FROM `+progressSource(userID)+`
                 WHERE book_id = books.id), 0)
FROM books
WHERE id = ? AND available = 1
`, id).Scan(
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

	return book, err
}

// UpdatePageCount persists the supplied page count for a book ID and returns the database write error.
func UpdatePageCount(db *sql.DB, id string, count int) error {
	_, err := db.Exec(`
UPDATE books
SET page_count = ?
WHERE id = ?
AND page_count != ?
`, count, id, count)

	return err
}
func ListBooks(db *sql.DB, search string, format string, limit int, offset int, status ...string) (LibraryResult, error) {
	return ListBooksForUser("", db, search, format, limit, offset, status...)
}
func GetBook(db *sql.DB, id string) (BookRecord, error) {
	return GetBookForUser("", db, id)
}
