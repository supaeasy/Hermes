package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// migrateMetronIssues keeps what Metron says about original issues,
// so that every issue is requested only once. Issues without
// checked_at wait for their request; empty details mean unknown.
func migrateMetronIssues(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS metron_issues (
    gcd_id INTEGER PRIMARY KEY,
    checked_at INTEGER,
    details TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS metron_issue_books (
    book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
    gcd_id INTEGER NOT NULL,
    PRIMARY KEY (book_id, gcd_id)
) WITHOUT ROWID;

CREATE INDEX IF NOT EXISTS idx_metron_issue_books ON metron_issue_books(gcd_id);
`)

	return err
}

// QueueMetronIssues remembers the original issues of a comic.
func QueueMetronIssues(ctx context.Context, db *sql.DB, bookID string, ids []int64) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM metron_issue_books WHERE book_id = ?`, bookID); err != nil {
		return err
	}

	for _, id := range ids {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO metron_issues (gcd_id) VALUES (?)`, id,
		); err != nil {
			return err
		}

		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO metron_issue_books (book_id, gcd_id) VALUES (?, ?)`, bookID, id,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}

// NextMetronIssue returns an issue that was not requested yet, or
// one that was unknown three months ago.
func NextMetronIssue(ctx context.Context, db *sql.DB) (int64, error) {
	var id int64

	err := db.QueryRowContext(ctx, `
SELECT i.gcd_id
FROM metron_issues i
WHERE (i.checked_at IS NULL
    OR (i.details = '' AND i.checked_at < unixepoch() - 90 * 86400))
  AND (EXISTS (SELECT 1 FROM metron_issue_books b WHERE b.gcd_id = i.gcd_id)
      OR EXISTS (SELECT 1 FROM metron_timeline_issues t WHERE t.gcd_id = i.gcd_id))
-- The library comes first, timelines follow in the order they were asked for.
ORDER BY i.checked_at IS NOT NULL,
    NOT EXISTS (SELECT 1 FROM metron_issue_books b WHERE b.gcd_id = i.gcd_id),
    (SELECT t.rowid FROM metron_timeline_issues t WHERE t.gcd_id = i.gcd_id),
    i.gcd_id
LIMIT 1
`).Scan(&id)

	return id, err
}

// SaveMetronIssue keeps an answer; nil details mean that Metron does
// not know the issue. Comics whose issues are all answered are
// described again if there is something new.
func SaveMetronIssue(ctx context.Context, db *sql.DB, id int64, details *BookMetadata) error {
	encoded := ""

	if details != nil {
		data, err := json.Marshal(details)
		if err != nil {
			return err
		}

		encoded = string(data)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.Exec(`
UPDATE metron_issues SET checked_at = unixepoch(), details = ? WHERE gcd_id = ?
`, encoded, id); err != nil {
		return err
	}

	if _, err := tx.Exec(`
DELETE FROM book_details
WHERE book_id IN (SELECT book_id FROM metron_issue_books WHERE gcd_id = ?)
  AND EXISTS (
      SELECT 1 FROM metron_issue_books b JOIN metron_issues i ON i.gcd_id = b.gcd_id
      WHERE b.book_id = book_details.book_id AND i.details != '')
  AND NOT EXISTS (
      SELECT 1 FROM metron_issue_books b JOIN metron_issues i ON i.gcd_id = b.gcd_id
      WHERE b.book_id = book_details.book_id AND i.checked_at IS NULL)
`, id); err != nil {
		return err
	}

	return tx.Commit()
}

// MetronIssues returns the known details of the given issues.
func MetronIssues(ctx context.Context, db *sql.DB, ids []int64) (map[int64]BookMetadata, error) {
	result := make(map[int64]BookMetadata)

	for _, id := range ids {
		var encoded string

		err := db.QueryRowContext(ctx,
			`SELECT details FROM metron_issues WHERE gcd_id = ?`, id,
		).Scan(&encoded)

		if errors.Is(err, sql.ErrNoRows) || err == nil && strings.TrimSpace(encoded) == "" {
			continue
		}

		if err != nil {
			return nil, err
		}

		var details BookMetadata

		if err := json.Unmarshal([]byte(encoded), &details); err != nil {
			return nil, err
		}

		result[id] = details
	}

	return result, nil
}

// MetronStats counts original issues of the library.
type MetronStats struct {
	Issues  int `json:"issues"`
	Checked int `json:"issuesChecked"`
	Found   int `json:"issuesFound"`
}

// GetMetronStats reports the progress of the requests.
func GetMetronStats(ctx context.Context, db *sql.DB) (MetronStats, error) {
	var s MetronStats

	err := db.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(checked_at IS NOT NULL), 0), COALESCE(SUM(details != ''), 0)
FROM metron_issues i
WHERE EXISTS (SELECT 1 FROM metron_issue_books b WHERE b.gcd_id = i.gcd_id)
`).Scan(&s.Issues, &s.Checked, &s.Found)

	return s, err
}
