package database

import "database/sql"

// bookLanguage returns an SQL expression for the language of a book:
// "de", "en" or empty. Manual metadata comes first.
func bookLanguage(alias string) string {
	return `COALESCE((
    SELECT CASE substr(lower(trim(COALESCE(o.language, m.language, ''))), 1, 2)
        WHEN 'de' THEN 'de'
        WHEN 'ge' THEN 'de'
        WHEN 'en' THEN 'en'
    END
    FROM books src
    LEFT JOIN book_metadata m
        ON m.book_id = src.id
        AND m.source_modified = src.modified
        AND m.source_size = src.size
    LEFT JOIN book_metadata_overrides o
        ON o.book_id = src.id
    WHERE src.id = ` + alias + `.id
), '')`
}

// ListAvailableLanguages returns the languages of available books in
// the selected library, or in all libraries without an ID.
func ListAvailableLanguages(db *sql.DB, libraryID string) ([]string, error) {
	languages := make([]string, 0)

	rows, err := db.Query(`
SELECT DISTINCT `+bookLanguage("books")+` AS language
FROM books
WHERE available = 1 AND (? = '' OR library_id = ?) AND language != ''
ORDER BY language
`, libraryID, libraryID)

	if err != nil {
		return languages, err
	}

	defer rows.Close()

	for rows.Next() {
		var language string

		if err := rows.Scan(&language); err != nil {
			return languages, err
		}

		languages = append(languages, language)
	}

	return languages, rows.Err()
}
