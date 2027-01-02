package database

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// CoverMatch records the catalog issue whose published cover
// equals the first page of a local archive. IssueID is zero
// when no candidate matched; Reason then says why.
type CoverMatch struct {
	BookID    string
	Modified  int64
	Size      int64
	Version   string
	IssueID   int64
	Series    string
	Number    string
	Publisher string
	Language  string
	StartYear *int
	Year      *int
	Distance  int
	Reason    string
	// Franchise is the universe of a translated issue, if known.
	Franchise string
	// SuggestedIssue waits for the decision of an administrator, who can
	// compare it with SuggestedPage. The comic is not identified until then.
	SuggestedIssue int64
	SuggestedPage  int
}

// ManualMatch is the reason of an issue chosen by an administrator.
const ManualMatch = "manual"

// OwnMatch is the reason of a comic the catalog does not list, such as a
// fan edition. An administrator entered its series; IssueID is zero.
const OwnMatch = "own"

// byHand is true for results that recognition must not replace.
func byHand(reason string) bool {
	return reason == ManualMatch || reason == OwnMatch
}

func migrateCoverMatches(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS cover_matches (
    book_id TEXT PRIMARY KEY,
    modified INTEGER NOT NULL,
    size INTEGER NOT NULL,
    version TEXT NOT NULL,
    issue_id INTEGER NOT NULL,
    series TEXT NOT NULL,
    number TEXT NOT NULL,
    publisher TEXT NOT NULL,
    language TEXT NOT NULL,
    start_year INTEGER,
    year INTEGER,
    distance INTEGER NOT NULL,
    checked_at INTEGER NOT NULL DEFAULT (unixepoch()),

    FOREIGN KEY(book_id) REFERENCES books(id)
        ON DELETE CASCADE
)`)

	if err != nil {
		return err
	}

	// A missing franchise marks matches of older versions.
	for _, column := range []struct{ name, definition string }{
		{"reason", "TEXT NOT NULL DEFAULT ''"},
		{"franchise", "TEXT"},
		{"contents", "TEXT"},
		{"suggested_issue", "INTEGER NOT NULL DEFAULT 0"},
		{"suggested_page", "INTEGER NOT NULL DEFAULT 0"},
	} {
		var exists bool

		if err := db.QueryRow(`
SELECT COUNT(*) FROM pragma_table_info('cover_matches')
WHERE name = ?
`, column.name).Scan(&exists); err != nil {
			return err
		}

		if exists {
			continue
		}

		if _, err := db.Exec(
			"ALTER TABLE cover_matches ADD COLUMN " +
				column.name + " " + column.definition,
		); err != nil {
			return err
		}
	}

	return nil
}

// contentsBooks selects translated comics and collections whose
// original issues can be linked.
const contentsBooks = `
FROM cover_matches c
JOIN books b ON b.id = c.book_id
    AND b.modified = c.modified AND b.size = c.size
JOIN libraries l ON l.id = b.library_id
WHERE b.available = 1 AND l.type IN ('comics', 'mixed')
  AND ((c.issue_id > 0 AND c.language NOT IN ('en', ''))
      OR (c.issue_id = 0 AND c.reason = 'range'))
  AND c.contents IS NOT '` + noOriginals + `'
`

// openOriginals selects those of them without any original issue.
const openOriginals = contentsBooks + `
  AND NOT EXISTS (SELECT 1 FROM collected_editions ce WHERE ce.book_id = b.id)
`

// NextBookForContents returns the next comic whose contents were
// not looked up with this version, and its catalog issue.
func NextBookForContents(
	ctx context.Context,
	db *sql.DB,
	version string,
) (BookRecord, int64, error) {
	var book BookRecord
	var issueID int64

	err := db.QueryRowContext(ctx, `
SELECT b.id, b.relative_path, b.modified, b.size, c.issue_id`+contentsBooks+`
  AND c.contents IS NOT ?
ORDER BY b.relative_path
LIMIT 1
`, version).Scan(
		&book.ID, &book.RelativePath, &book.Modified, &book.Size, &issueID,
	)

	return book, issueID, err
}

// CollectionsWithoutContents lists collections of several issues whose
// contents are not known.
func CollectionsWithoutContents(ctx context.Context, db *sql.DB) ([]BookRecord, error) {
	rows, err := db.QueryContext(ctx, `
SELECT b.id, b.relative_path, b.modified, b.size`+openOriginals+`
  AND c.reason = 'range'
ORDER BY b.relative_path
`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var books []BookRecord

	for rows.Next() {
		var book BookRecord

		if err := rows.Scan(&book.ID, &book.RelativePath, &book.Modified, &book.Size); err != nil {
			return nil, err
		}

		books = append(books, book)
	}

	return books, rows.Err()
}

// SetContentsVersion marks the contents of a comic as looked up.
func SetContentsVersion(ctx context.Context, db *sql.DB, bookID, version string) error {
	_, err := db.ExecContext(ctx,
		`UPDATE cover_matches SET contents = ? WHERE book_id = ? AND contents IS NOT ?`,
		version, bookID, noOriginals,
	)

	return err
}

// ContentsStats counts comics with linked original issues.
type ContentsStats struct {
	Linkable    int `json:"linkable"`
	Linked      int `json:"linked"`
	LinkPending int `json:"linkPending"`
}

// GetContentsStats counts links and the comics still to be read.
func GetContentsStats(db *sql.DB, version string) (ContentsStats, error) {
	var s ContentsStats

	err := db.QueryRow(`
SELECT COUNT(*),
    COALESCE(SUM(EXISTS (
        SELECT 1 FROM collected_editions ce WHERE ce.book_id = b.id
    )), 0),
    COALESCE(SUM(c.contents IS NOT ?), 0)`+contentsBooks,
		version,
	).Scan(&s.Linkable, &s.Linked, &s.LinkPending)

	return s, err
}

// MatchesWithoutFranchise returns the catalog issue of each
// matched book that was identified before franchises were stored.
func MatchesWithoutFranchise(ctx context.Context, db *sql.DB) (map[string]int64, error) {
	rows, err := db.QueryContext(ctx, `
SELECT book_id, issue_id FROM cover_matches
WHERE issue_id > 0 AND franchise IS NULL`)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make(map[string]int64)

	for rows.Next() {
		var book string
		var issue int64

		if err := rows.Scan(&book, &issue); err != nil {
			return nil, err
		}

		result[book] = issue
	}

	return result, rows.Err()
}

// SetCoverFranchise stores a franchise and applies it.
func SetCoverFranchise(ctx context.Context, db *sql.DB, bookID, franchise string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.Exec(
		`UPDATE cover_matches SET franchise = ? WHERE book_id = ?`,
		franchise, bookID,
	); err != nil {
		return err
	}

	if err := refreshBookUniverse(tx, bookID); err != nil {
		return err
	}

	return tx.Commit()
}

// coverUniverseSuggestions uses the franchise of a translated
// issue unless its identity was corrected by hand.
func coverUniverseSuggestions(
	executor metadataExecutor,
	bookID string,
) ([]UniverseSuggestion, error) {
	var franchise string

	err := executor.QueryRow(`
SELECT c.franchise
FROM cover_matches c
JOIN books b ON b.id = c.book_id
    AND b.modified = c.modified AND b.size = c.size
WHERE c.book_id = ? AND c.issue_id > 0
  AND c.franchise IN ('dc', 'marvel')
  AND NOT EXISTS (
      SELECT 1 FROM book_metadata_overrides o
      WHERE o.book_id = c.book_id
        AND (o.series IS NOT NULL OR o.publisher IS NOT NULL)
  )
`, bookID).Scan(&franchise)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return []UniverseSuggestion{{
		UniverseID: franchise,
		Evidence:   "translated_original",
	}}, nil
}

// coverMatchBooks selects the comics recognition is responsible
// for, joined with their current result. Takes the version.
const coverMatchBooks = `
FROM books b
JOIN libraries l ON l.id = b.library_id
JOIN book_metadata m ON m.book_id = b.id
    AND m.source_modified = b.modified
    AND m.source_size = b.size
LEFT JOIN cover_matches c ON c.book_id = b.id
    AND c.modified = b.modified
    AND c.size = b.size
    AND (c.issue_id > 0 OR c.reason = 'own' OR c.suggested_issue > 0 OR c.version = ?)
WHERE b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND m.source = 'filename'
`

// CoverMatchStats counts recognition results.
type CoverMatchStats struct {
	Total     int `json:"total"`
	Matched   int `json:"matched"`
	Unmatched int `json:"unmatched"`
	Pending   int `json:"pending"`
}

// identified is true for comics found in the catalog or put into an own
// series and for collections with known contents.
const identified = `(c.issue_id > 0 OR c.reason = 'own' OR (c.reason = 'range' AND EXISTS (
    SELECT 1 FROM collected_editions e WHERE e.book_id = b.id
      AND e.source_modified = b.modified AND e.source_size = b.size)))`

// GetCoverMatchStats counts results of the current version.
func GetCoverMatchStats(db *sql.DB, version string) (CoverMatchStats, error) {
	var s CoverMatchStats

	err := db.QueryRow(`
SELECT COUNT(*), COALESCE(SUM(`+identified+`), 0),
    COALESCE(SUM(c.book_id IS NOT NULL AND NOT `+identified+`), 0)`+coverMatchBooks,
		version,
	).Scan(&s.Total, &s.Matched, &s.Unmatched)

	s.Pending = s.Total - s.Matched - s.Unmatched

	return s, err
}

// CoverMatchEntry describes one result for administrators.
type CoverMatchEntry struct {
	BookID    string `json:"bookId"`
	File      string `json:"file"`
	Series    string `json:"series"`
	Number    string `json:"number"`
	Publisher string `json:"publisher"`
	StartYear *int   `json:"startYear"`
	Distance  int    `json:"distance"`
	Reason    string `json:"reason"`

	SuggestedIssue int64 `json:"suggestedIssue"`
	// Contents names the original issues inside.
	Contents string `json:"contents"`
}

// ListCoverMatches returns matches, least certain first, or the
// comics that were not identified, those with a suggestion first.
func ListCoverMatches(db *sql.DB, version string, matched bool) ([]CoverMatchEntry, error) {
	rows, err := db.Query(`
SELECT b.id, b.relative_path, c.series, c.number,
    c.publisher, c.start_year, c.distance, c.reason, c.suggested_issue,
    COALESCE((
        SELECT group_concat(json_extract(ci.reference_json, '$.series')
            || ' #' || json_extract(ci.reference_json, '$.number'), ', ')
        FROM collected_edition_issues ci WHERE ci.book_id = b.id
    ), '')`+coverMatchBooks+`
  AND c.book_id IS NOT NULL AND `+identified+` = ?
ORDER BY c.suggested_issue = 0, c.reason != 'name', c.distance DESC, b.relative_path
LIMIT 1000
`, version, matched)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]CoverMatchEntry, 0)

	for rows.Next() {
		var e CoverMatchEntry

		if err := rows.Scan(
			&e.BookID, &e.File, &e.Series, &e.Number,
			&e.Publisher, &e.StartYear, &e.Distance, &e.Reason, &e.SuggestedIssue, &e.Contents,
		); err != nil {
			return nil, err
		}

		result = append(result, e)
	}

	return result, rows.Err()
}

// RetryCoverMatches forgets unsuccessful results. Collections and own
// series are never compared with covers, and suggestions wait for a decision.
func RetryCoverMatches(db *sql.DB) (int64, error) {
	result, err := db.Exec(`DELETE FROM cover_matches WHERE issue_id = 0 AND reason NOT IN ('range', 'own') AND suggested_issue = 0`)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// BooksWithoutCoverMatch lists comics that are in the catalog by
// name but whose cover equals no published one.
func BooksWithoutCoverMatch(ctx context.Context, db *sql.DB, version string) ([]BookRecord, error) {
	return coverMatchList(ctx, db, `c.reason = 'cover'`, version)
}

// CoverSuggestion returns the issue and page an administrator has to
// decide on, zero if there is none.
func CoverSuggestion(ctx context.Context, db *sql.DB, book BookRecord) (issueID int64, page int, err error) {
	err = db.QueryRowContext(ctx, `
SELECT suggested_issue, suggested_page FROM cover_matches
WHERE book_id = ? AND modified = ? AND size = ?
`, book.ID, book.Modified, book.Size).Scan(&issueID, &page)

	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}

	return issueID, page, err
}

// RejectCoverSuggestion leaves the comic unidentified.
func RejectCoverSuggestion(ctx context.Context, db *sql.DB, bookID string) error {
	_, err := db.ExecContext(ctx,
		`UPDATE cover_matches SET suggested_issue = 0, suggested_page = 0 WHERE book_id = ?`, bookID)

	return err
}

// UnidentifiedBooks lists comics that recognition did not identify and
// that have no suggestion, or only the given one. Collections and own
// series are left out.
func UnidentifiedBooks(ctx context.Context, db *sql.DB, version, bookID string) ([]BookRecord, error) {
	return coverMatchList(ctx, db, `c.reason NOT IN ('range', 'own')
  AND (b.id = ? OR (? = '' AND c.suggested_issue = 0))`, version, bookID, bookID)
}

func coverMatchList(ctx context.Context, db *sql.DB, condition string, args ...any) ([]BookRecord, error) {
	rows, err := db.QueryContext(ctx, `
SELECT b.id, b.relative_path, b.modified, b.size`+coverMatchBooks+`
  AND c.issue_id = 0 AND `+condition+`
ORDER BY b.relative_path
`, args...)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var books []BookRecord

	for rows.Next() {
		var book BookRecord

		if err := rows.Scan(&book.ID, &book.RelativePath, &book.Modified, &book.Size); err != nil {
			return nil, err
		}

		books = append(books, book)
	}

	return books, rows.Err()
}

// FolderCoverMatch is a comic identified by its cover.
type FolderCoverMatch struct {
	RelativePath string
	CoverMatch
}

// FolderCoverMatches lists the comics in the folder of a comic that
// were identified by their cover.
func FolderCoverMatches(ctx context.Context, db *sql.DB, book BookRecord) ([]FolderCoverMatch, error) {
	folder := book.RelativePath[:strings.LastIndex(book.RelativePath, "/")+1]

	rows, err := db.QueryContext(ctx, `
SELECT b.relative_path, c.issue_id, c.series, c.number, c.publisher, c.language, c.start_year
FROM cover_matches c
JOIN books b ON b.id = c.book_id AND b.modified = c.modified AND b.size = c.size
JOIN books s ON s.id = ? AND s.library_id = b.library_id
WHERE c.issue_id > 0 AND c.reason = '' AND b.available = 1
  AND substr(b.relative_path, 1, length(?)) = ?
  AND instr(substr(b.relative_path, length(?) + 1), '/') = 0
`, book.ID, folder, folder, folder)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var matches []FolderCoverMatch

	for rows.Next() {
		var m FolderCoverMatch

		if err := rows.Scan(
			&m.RelativePath, &m.IssueID, &m.Series, &m.Number,
			&m.Publisher, &m.Language, &m.StartYear,
		); err != nil {
			return nil, err
		}

		matches = append(matches, m)
	}

	return matches, rows.Err()
}

// GetCoverMatch returns the match or own series for the current archive
// contents, or sql.ErrNoRows when there is none.
func GetCoverMatch(db *sql.DB, book BookRecord) (CoverMatch, error) {
	m := CoverMatch{BookID: book.ID, Modified: book.Modified, Size: book.Size}

	err := db.QueryRow(`
SELECT version, issue_id, series, number, publisher,
    language, start_year, year, distance, reason
FROM cover_matches
WHERE book_id = ? AND modified = ? AND size = ? AND (issue_id > 0 OR reason = 'own')
`, book.ID, book.Modified, book.Size).Scan(
		&m.Version, &m.IssueID, &m.Series, &m.Number, &m.Publisher,
		&m.Language, &m.StartYear, &m.Year, &m.Distance, &m.Reason,
	)

	return m, err
}

// NextBookForCoverMatch returns the next comic after the given
// path that has no embedded metadata and was not checked with
// this version. Successful matches are never repeated.
func NextBookForCoverMatch(
	ctx context.Context,
	db *sql.DB,
	version, after string,
) (BookRecord, error) {
	var book BookRecord

	err := db.QueryRowContext(ctx, `
SELECT b.id, b.relative_path, b.modified, b.size`+coverMatchBooks+`
  AND c.book_id IS NULL
  AND b.relative_path > ?
ORDER BY b.relative_path
LIMIT 1
`, version, after).Scan(
		&book.ID, &book.RelativePath, &book.Modified, &book.Size,
	)

	return book, err
}

// SaveCoverMatch stores a result. A match also reopens the
// metadata job so the normal extraction applies it.
func SaveCoverMatch(ctx context.Context, db *sql.DB, m CoverMatch) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	var previous int64
	var reason string
	var contents *string

	if err := tx.QueryRow(`
SELECT issue_id, reason, contents FROM cover_matches WHERE book_id = ? AND modified = ? AND size = ?
`, m.BookID, m.Modified, m.Size).Scan(&previous, &reason, &contents); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if !byHand(m.Reason) {
		// The choice was made while this comic was being checked.
		if byHand(reason) {
			return nil
		}
	} else if previous > 0 && previous != m.IssueID {
		// The original issues belong to the wrong match.
		if _, err := tx.Exec(`DELETE FROM collected_editions WHERE book_id = ? AND source != ?`,
			m.BookID, ManualContents); err != nil {
			return err
		}
	}

	// The same result needs no new search for originals, and that a
	// comic has none stays true.
	if previous != m.IssueID || (reason != m.Reason && (contents == nil || *contents != noOriginals)) {
		contents = nil
	}

	if _, err := tx.Exec(`
INSERT OR REPLACE INTO cover_matches (
    book_id, modified, size, version, issue_id, series, number,
    publisher, language, start_year, year, distance, reason, franchise, contents,
    suggested_issue, suggested_page
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
`, m.BookID, m.Modified, m.Size, m.Version, m.IssueID, m.Series, m.Number,
		m.Publisher, m.Language, m.StartYear, m.Year, m.Distance, m.Reason,
		m.Franchise, contents, m.SuggestedIssue, m.SuggestedPage,
	); err != nil {
		return err
	}

	if m.Reason == OwnMatch {
		// Earlier corrections would hide what was entered now.
		if _, err := tx.Exec(`
UPDATE book_metadata_overrides
SET series = NULL, number = NULL, number_kind = NULL, publisher = NULL, updated_at = unixepoch()
WHERE book_id = ?`, m.BookID); err != nil {
			return err
		}
	}

	if m.IssueID > 0 || m.Reason == OwnMatch {
		if err := requeueMetadata(tx, m.BookID, m.Modified, m.Size); err != nil {
			return err
		}
	}

	// The description belongs to the previous match.
	if _, err := tx.Exec(`DELETE FROM book_details WHERE book_id = ?`, m.BookID); err != nil {
		return err
	}

	return tx.Commit()
}
