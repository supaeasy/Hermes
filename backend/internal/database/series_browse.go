package database

import (
	"database/sql"
	"errors"
	"strings"
)

// SeriesSummary represents a browsable series with its
// available book count, reading progress and cover reference.
type SeriesSummary struct {
	SeriesRecord
	BookCount      int    `json:"bookCount"`
	CompletedCount int    `json:"completedCount"`
	ReadingCount   int    `json:"readingCount"`
	CoverBookID    string `json:"coverBookId"`
	CoverModified  int64  `json:"coverModified"`
	CoverSize      int64  `json:"coverSize"`
}

// SeriesListResult represents a paginated series collection.
type SeriesListResult struct {
	Series []SeriesSummary `json:"series"`
	// Languages lists the languages to choose from.
	Languages []string `json:"languages"`
	Total     int      `json:"total"`
	Limit     int      `json:"limit"`
	Offset    int      `json:"offset"`
}

// currentSeriesMembership excludes unavailable archives
// and stale metadata or series assignments.
const currentSeriesMembership = `
FROM series_books sb
JOIN series s ON s.id = sb.series_id
JOIN books b ON b.id = sb.book_id
JOIN book_metadata m ON m.book_id = b.id
JOIN book_series_context c ON c.book_id = b.id
LEFT JOIN book_metadata_overrides o ON o.book_id = b.id
WHERE b.available = 1
  AND b.library_id = s.library_id
  AND sb.source_modified = b.modified
  AND sb.source_size = b.size
  AND m.source_modified = b.modified
  AND m.source_size = b.size
  AND c.source_modified = b.modified
  AND c.source_size = b.size
`

// SeriesOfBook returns the series a comic belongs to, or "" for none.
func SeriesOfBook(db *sql.DB, bookID string) (string, error) {
	var id string
	err := db.QueryRow(
		"SELECT s.id "+currentSeriesMembership+" AND b.id = ?", bookID,
	).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	return id, err
}

// ListSeries returns available series with aggregate reading
// progress, optional library filtering and title search. The optional
// language (de or en) keeps series with at least one such book.
// started keeps series with something read and something left to
// read, the last read one first.
//
// No source archives are opened during this operation.
func ListSeriesForUser(userID string,
	db *sql.DB,
	libraryID string,
	search string,
	limit int,
	offset int,
	started bool,
	language ...string,
) (SeriesListResult, error) {
	if limit <= 0 {
		limit = 100
	}

	if limit > 500 {
		limit = 500
	}

	if offset < 0 {
		offset = 0
	}

	result := SeriesListResult{
		Series: make([]SeriesSummary, 0),
		Limit:  limit,
		Offset: offset,
	}

	languages, err := ListAvailableLanguages(db, libraryID)
	if err != nil {
		return result, err
	}

	result.Languages = languages

	filter := " AND b.id NOT IN " + hiddenVersions(progressSource(userID))
	args := make([]any, 0, 4)

	if libraryID != "" {
		filter += " AND s.library_id = ?"
		args = append(args, libraryID)
	}

	search = strings.TrimSpace(search)

	if search != "" {
		filter += " AND instr(lower(s.name), lower(?)) > 0"
		args = append(args, search)
	}

	if len(language) > 0 && language[0] != "" {
		filter += ` AND s.id IN (
    SELECT member.series_id
    FROM series_books member
    JOIN books translated ON translated.id = member.book_id
    WHERE translated.available = 1 AND ` + bookLanguage("translated") + ` = ?)`
		args = append(args, language[0])
	}

	having, order := "", ""

	if started {
		having = `
HAVING MAX(rp.completed = 1 OR rp.current_page > 0) = 1
   AND SUM(COALESCE(rp.completed, 0)) < COUNT(*)`
		order = "MAX(rp.updated_at) DESC,"
	}

	query := `
WITH current_books AS (
    SELECT s.id AS series_id, b.id AS book_id` + currentSeriesMembership + filter + `
)
SELECT COUNT(*) FROM (
    SELECT cb.series_id
    FROM current_books cb
    LEFT JOIN ` + progressSource(userID) + ` rp ON rp.book_id = cb.book_id
    GROUP BY cb.series_id` + having + `
)
`

	if err := db.QueryRow(
		query, args...,
	).Scan(&result.Total); err != nil {
		return result, err
	}

	query = `
WITH current_books AS (
    SELECT
        s.id AS series_id,
        b.id AS book_id,
        b.title AS book_title,
        COALESCE(o.number, m.number) AS book_number,
        b.modified AS book_modified,
        b.size AS book_size` + currentSeriesMembership + filter + `
),
ranked_books AS (
    SELECT
        cb.*,
        ROW_NUMBER() OVER (
            PARTITION BY cb.series_id
            ORDER BY
                CASE WHEN cb.book_number = '' THEN 1 ELSE 0 END,
                CAST(cb.book_number AS REAL),
                cb.book_number COLLATE NOCASE,
                cb.book_title COLLATE NOCASE,
                cb.book_id
        ) AS cover_rank
    FROM current_books cb
)
SELECT
    s.id,
    s.library_id,
    s.name,
    s.publisher,
    s.start_year,
    s.run_volume,
    COUNT(rb.book_id),
    SUM(CASE WHEN rp.completed = 1 THEN 1 ELSE 0 END),
    SUM(CASE
        WHEN rp.completed = 0 AND rp.current_page > 0
        THEN 1 ELSE 0
    END),
    MAX(CASE
        WHEN rb.cover_rank = 1 THEN rb.book_id
        ELSE ''
    END),
    MAX(CASE
        WHEN rb.cover_rank = 1 THEN rb.book_modified
        ELSE NULL
    END),
    MAX(CASE
        WHEN rb.cover_rank = 1 THEN rb.book_size
        ELSE NULL
    END)
FROM ranked_books rb
JOIN series s ON s.id = rb.series_id
LEFT JOIN ` + progressSource(userID) + ` rp ON rp.book_id = rb.book_id
GROUP BY s.id` + having + `
ORDER BY ` + order + `
    s.name COLLATE NOCASE,
    s.start_year,
    s.run_volume,
    s.id
LIMIT ? OFFSET ?
`

	args = append(args, limit, offset)

	rows, err := db.Query(query, args...)
	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var item SeriesSummary

		if err := rows.Scan(
			&item.ID,
			&item.LibraryID,
			&item.Name,
			&item.Publisher,
			&item.StartYear,
			&item.RunVolume,
			&item.BookCount,
			&item.CompletedCount,
			&item.ReadingCount,
			&item.CoverBookID,
			&item.CoverModified,
			&item.CoverSize,
		); err != nil {
			return result, err
		}

		result.Series = append(result.Series, item)
	}

	return result, rows.Err()
}
func ListSeries(db *sql.DB, libraryID string, search string, limit int, offset int) (SeriesListResult, error) {
	return ListSeriesForUser("", db, libraryID, search, limit, offset, false)
}
