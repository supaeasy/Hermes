package database

import (
	"database/sql"
	"sort"
	"strings"
)

// SeriesBook extends the existing reader-compatible book
// record with extracted issue and publication information.
type SeriesBook struct {
	BookRecord
	MetadataTitle string `json:"metadataTitle"`
	Number        string `json:"number"`
	NumberKind    string `json:"numberKind"`
	Year          *int   `json:"year"`
}

// SeriesDetail contains a series, its naturally ordered
// books and the recommended next book to read.
type SeriesDetail struct {
	SeriesSummary
	Books      []SeriesBook `json:"books"`
	NextBookID string       `json:"nextBookId"`
}

// GetSeriesDetail retrieves current series membership,
// reading progress and issue information without opening
// any source archives.
//
// Returns sql.ErrNoRows when no available series exists.
func GetSeriesDetailForUser(userID string,
	db *sql.DB,
	seriesID string,
) (SeriesDetail, error) {
	result := SeriesDetail{
		Books: make([]SeriesBook, 0),
	}

	badges, err := loadBookBadges(db, userID)
	if err != nil {
		return result, err
	}

	query := `
SELECT
    s.id,
    s.library_id,
    s.name,
    s.publisher,
    s.start_year,
    s.run_volume,
    b.id,
    ` + bookDisplayTitle("b") + ` AS display_title,
    b.relative_path,
    b.format,
    b.size,
    b.modified,
    b.page_count,
    COALESCE(rp.current_page, 0),
    COALESCE(rp.completed, 0),
    COALESCE(o.title, m.title),
    COALESCE(o.number, m.number),
    COALESCE(o.number_kind, c.number_kind),
    COALESCE(o.year, m.year)
` + strings.Replace(
		currentSeriesMembership,
		"WHERE b.available = 1",
		`LEFT JOIN `+progressSource(userID)+` rp ON rp.book_id = b.id
WHERE b.available = 1`,
		1,
	) + `
AND s.id = ?
AND b.id NOT IN ` + hiddenVersions(progressSource(userID))

	rows, err := db.Query(query, seriesID)
	if err != nil {
		return result, err
	}

	defer rows.Close()

	for rows.Next() {
		var book SeriesBook

		if err := rows.Scan(
			&result.ID,
			&result.LibraryID,
			&result.Name,
			&result.Publisher,
			&result.StartYear,
			&result.RunVolume,
			&book.ID,
			&book.Title,
			&book.RelativePath,
			&book.Format,
			&book.Size,
			&book.Modified,
			&book.PageCount,
			&book.CurrentPage,
			&book.Completed,
			&book.MetadataTitle,
			&book.Number,
			&book.NumberKind,
			&book.Year,
		); err != nil {
			return result, err
		}

		badges.add(&book.BookRecord)
		result.Books = append(result.Books, book)

		if book.Completed {
			result.CompletedCount++
		} else if book.CurrentPage > 0 {
			result.ReadingCount++
		}
	}

	if err := rows.Err(); err != nil {
		return result, err
	}

	if len(result.Books) == 0 {
		return result, sql.ErrNoRows
	}

	sort.SliceStable(result.Books, func(i, j int) bool {
		return seriesBookLess(
			result.Books[i],
			result.Books[j],
		)
	})

	result.BookCount = len(result.Books)
	result.CoverBookID = result.Books[0].ID
	result.CoverModified = result.Books[0].Modified
	result.CoverSize = result.Books[0].Size

	// Prefer an unfinished book already being read.
	for _, book := range result.Books {
		if !book.Completed && book.CurrentPage > 0 {
			result.NextBookID = book.ID
			break
		}
	}

	// Otherwise select the first unread book in series order.
	if result.NextBookID == "" {
		for _, book := range result.Books {
			if !book.Completed {
				result.NextBookID = book.ID
				break
			}
		}
	}

	return result, nil
}

// seriesBookLess orders regular numbered books before
// annuals, then applies natural issue-number comparison
// and deterministic title and identity tie breakers.
func seriesBookLess(a, b SeriesBook) bool {
	aAnnual := a.NumberKind == "annual"
	bAnnual := b.NumberKind == "annual"

	if aAnnual != bAnnual {
		return !aAnnual
	}

	if comparison := CompareIssueNumbers(
		a.Number, b.Number,
	); comparison != 0 {
		return comparison < 0
	}

	left := strings.ToLower(a.Title)
	right := strings.ToLower(b.Title)

	if left != right {
		return left < right
	}

	return a.ID < b.ID
}
func GetSeriesDetail(db *sql.DB, seriesID string) (SeriesDetail, error) {
	return GetSeriesDetailForUser("", db, seriesID)
}
