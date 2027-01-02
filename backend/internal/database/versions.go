package database

import (
	"context"
	"database/sql"
	"encoding/json"
)

// anyProgress is the reading state of a book over all accounts.
const anyProgress = `(SELECT book_id, MAX(completed) AS completed, MAX(updated_at) AS updated_at
    FROM user_reading_progress GROUP BY book_id)`

// bookVersions returns an SQL relation of all numbered comics. Files of
// the same issue share a version_key: same series, kind of number,
// number and language, and the same year where the start of the series is
// unknown. The version with rank 1 stands for all of them in lists: the
// one that was read, else the largest file.
func bookVersions(progress string) string {
	return `(
SELECT k.book_id, k.version_key,
    COUNT(*) OVER (PARTITION BY k.version_key) AS versions,
    ROW_NUMBER() OVER (
        PARTITION BY k.version_key
        ORDER BY vp.completed DESC, vp.updated_at DESC, k.size DESC, k.book_id
    ) AS version_rank
FROM (
    SELECT b.id AS book_id, b.size AS size,
        s.id || '|' || COALESCE(o.number_kind, c.number_kind) || '|' ||
        ltrim(lower(trim(COALESCE(o.number, m.number))), '0') || '|' ||
        ` + bookLanguage("b") + ` || '|' ||
        CASE WHEN s.start_year IS NULL THEN COALESCE(o.year, m.year, '') ELSE '' END AS version_key
    ` + currentSeriesMembership + `
      AND trim(COALESCE(o.number, m.number)) != ''
) k
LEFT JOIN ` + progress + ` vp ON vp.book_id = k.book_id
)`
}

// hiddenVersions returns an SQL subquery of the books that another
// version stands for.
func hiddenVersions(progress string) string {
	return `(SELECT book_id FROM ` + bookVersions(progress) + ` WHERE version_rank > 1)`
}

// sameVersions returns an SQL subquery of all versions of one book,
// empty for a comic without a number.
func sameVersions() string {
	return `(SELECT book_id FROM ` + bookVersions(anyProgress) + ` WHERE version_key = (
    SELECT version_key FROM ` + bookVersions(anyProgress) + ` WHERE book_id = ?))`
}

// loadVersions returns the number of versions of each book that has more
// than one, and a JSON list of the books that another version stands for.
// Lists use it in several queries, since finding the versions takes longer
// than the rest of the list.
func loadVersions(executor comicCandidateQuerier, userID string) (counts map[string]int, hidden string, err error) {
	counts = make(map[string]int)
	others := make([]string, 0)

	err = eachRow(executor,
		`SELECT book_id, versions, version_rank FROM `+bookVersions(progressSource(userID))+` WHERE versions > 1`,
		func(scan func(...any) error) error {
			var id string
			var count, rank int

			if err := scan(&id, &count, &rank); err != nil {
				return err
			}

			counts[id] = count
			if rank > 1 {
				others = append(others, id)
			}

			return nil
		})
	if err != nil {
		return nil, "", err
	}

	encoded, err := json.Marshal(others)

	return counts, string(encoded), err
}

// bookBadges holds what lists show on a book besides its own record.
type bookBadges struct {
	versions map[string]int
	// hidden is a JSON list of the books that another version stands for.
	hidden     string
	originals  map[string]string
	arcs       storyArcs
	favourites map[string]bool
}

func loadBookBadges(executor comicCandidateQuerier, userID string) (bookBadges, error) {
	badges := bookBadges{originals: make(map[string]string), favourites: make(map[string]bool)}

	var err error
	if badges.versions, badges.hidden, err = loadVersions(executor, userID); err != nil {
		return badges, err
	}

	if badges.arcs, err = loadStoryArcs(executor); err != nil {
		return badges, err
	}

	rows, err := executor.Query(`
SELECT b.id, CASE WHEN c.contents IS NULL THEN 'pending' ELSE 'missing' END` + openOriginals)
	if err != nil {
		return badges, err
	}

	defer rows.Close()

	for rows.Next() {
		var id, state string
		if err := rows.Scan(&id, &state); err != nil {
			return badges, err
		}

		badges.originals[id] = state
	}

	if err := rows.Err(); err != nil {
		return badges, err
	}

	// The database has a single connection.
	rows.Close()

	marked, err := executor.Query(`SELECT book_id FROM ` + favouriteBooks(userID))
	if err != nil {
		return badges, err
	}

	defer marked.Close()

	for marked.Next() {
		var id string
		if err := marked.Scan(&id); err != nil {
			return badges, err
		}

		badges.favourites[id] = true
	}

	return badges, marked.Err()
}

func (b bookBadges) add(book *BookRecord) {
	book.Versions = b.versions[book.ID]
	book.Originals = b.originals[book.ID]
	book.StoryArcs = b.arcs.books[book.ID]
	book.Favourite = b.favourites[book.ID]
}

// BookVersionsForUser returns all files of the issue a book holds,
// itself included. The one that stands for the others comes first.
func BookVersionsForUser(userID string, db *sql.DB, id string) ([]BookRecord, error) {
	relation := bookVersions(progressSource(userID))

	rows, err := db.Query(`
SELECT book_id FROM `+relation+`
WHERE version_key = (SELECT version_key FROM `+relation+` WHERE book_id = ?)
ORDER BY version_rank
`, id)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var ids []string

	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}

		ids = append(ids, version)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	// The database has a single connection.
	rows.Close()

	if len(ids) == 0 {
		ids = []string{id}
	}

	books := make([]BookRecord, 0, len(ids))

	for _, version := range ids {
		book, err := GetBookForUser(userID, db, version)
		if err != nil {
			return nil, err
		}

		book.Versions = len(ids)
		books = append(books, book)
	}

	return books, nil
}

// MarkBookMissing takes a deleted comic out of the library the way a scan
// does. Its progress and corrections return if the file ever does.
func MarkBookMissing(ctx context.Context, db *sql.DB, id string) error {
	_, err := db.ExecContext(ctx,
		`UPDATE books SET available = 0, updated_at = unixepoch() WHERE id = ?`, id)

	return err
}

// DeleteVersion removes a book whose file was deleted. Reading progress,
// favourites, places in reading lists and everything entered by hand move to the
// kept version, unless that has its own.
func DeleteVersion(ctx context.Context, db *sql.DB, id, kept string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	for _, step := range []struct {
		query string
		args  []any
	}{
		{`PRAGMA defer_foreign_keys = ON`, nil},
		{`
INSERT INTO user_reading_progress (user_id, book_id, current_page, completed, updated_at)
SELECT p.user_id, k.id,
    CASE WHEN k.page_count > 0 THEN MIN(p.current_page, k.page_count) ELSE p.current_page END,
    p.completed, p.updated_at
FROM user_reading_progress p JOIN books k ON k.id = ?
WHERE p.book_id = ?
ON CONFLICT(user_id, book_id) DO UPDATE SET
    completed = MAX(user_reading_progress.completed, excluded.completed)
`, []any{kept, id}},
		{`UPDATE OR IGNORE user_favourites SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`UPDATE reading_timeline_entries SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`UPDATE chronology_placements SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`UPDATE catalog_comic_matches SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`UPDATE user_journey_steps SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`UPDATE OR IGNORE book_metadata_overrides SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`UPDATE OR IGNORE comic_universe_memberships SET book_id = ? WHERE book_id = ? AND source = 'manual'`,
			[]any{kept, id}},
		{`UPDATE OR IGNORE comic_universe_manual_modes SET book_id = ? WHERE book_id = ?`, []any{kept, id}},
		{`
DELETE FROM collected_editions
WHERE book_id = ? AND source != ?
  AND EXISTS (SELECT 1 FROM collected_editions WHERE book_id = ? AND source = ?)
`, []any{kept, ManualContents, id, ManualContents}},
		{`
UPDATE OR IGNORE collected_editions
SET book_id = ?,
    source_modified = (SELECT modified FROM books WHERE id = ?),
    source_size = (SELECT size FROM books WHERE id = ?)
WHERE book_id = ? AND source = ?
`, []any{kept, kept, kept, id, ManualContents}},
		{`
UPDATE cover_matches SET contents = ?
WHERE book_id = ? AND EXISTS (SELECT 1 FROM cover_matches WHERE book_id = ? AND contents = ?)
  AND NOT EXISTS (SELECT 1 FROM collected_editions WHERE book_id = ?)
`, []any{noOriginals, kept, id, noOriginals, kept}},
		// Page numbers belong to the deleted file.
		{`
UPDATE collected_edition_issues SET book_id = ?, page_start = NULL
WHERE book_id = ? AND NOT EXISTS (SELECT 1 FROM collected_editions WHERE book_id = ?)
`, []any{kept, id, id}},
		{`DELETE FROM books WHERE id = ?`, []any{id}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return err
		}
	}

	if err := refreshBookUniverse(tx, kept); err != nil {
		return err
	}

	return tx.Commit()
}
