package database

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

func migrateMetronArcs(db *sql.DB) error {
	_, err := db.Exec(`
CREATE TABLE IF NOT EXISTS metron_arcs (
    name TEXT PRIMARY KEY COLLATE NOCASE,
    checked_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS metron_arc_issues (
    arc TEXT NOT NULL COLLATE NOCASE,
    position INTEGER NOT NULL,
    series TEXT NOT NULL,
    start_year INTEGER NOT NULL,
    number TEXT NOT NULL,
    PRIMARY KEY (arc, position)
) WITHOUT ROWID;

-- Issues of a timeline whose story arcs were asked for.
CREATE TABLE IF NOT EXISTS metron_timeline_issues (
    gcd_id INTEGER PRIMARY KEY,
    continuity_id TEXT NOT NULL,
    series TEXT NOT NULL,
    start_year INTEGER NOT NULL,
    number TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_metron_timeline_continuity
    ON metron_timeline_issues(continuity_id);
`)

	return err
}

// ArcIssue is one issue of a story arc, in reading order.
type ArcIssue struct {
	Series    string
	StartYear int
	Number    string
}

// NextMetronArc returns a story arc of an issue in the library that
// was not looked up yet; sql.ErrNoRows means none is left.
func NextMetronArc(ctx context.Context, db *sql.DB) (string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT DISTINCT json_extract(details, '$.storyArc')
FROM metron_issues
WHERE details != '' AND COALESCE(json_extract(details, '$.storyArc'), '') != ''
`)
	if err != nil {
		return "", err
	}

	var names []string

	for rows.Next() {
		var arcs string
		if err := rows.Scan(&arcs); err != nil {
			rows.Close()
			return "", err
		}

		names = append(names, strings.Split(arcs, ", ")...)
	}

	rows.Close()

	if err := rows.Err(); err != nil {
		return "", err
	}

	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}

		var checked int
		err := db.QueryRowContext(ctx, `SELECT 1 FROM metron_arcs WHERE name = ?`, name).Scan(&checked)
		if err == sql.ErrNoRows {
			return name, nil
		}

		if err != nil {
			return "", err
		}
	}

	return "", sql.ErrNoRows
}

// SaveMetronArc keeps the issues of a story arc; none means unknown.
func SaveMetronArc(ctx context.Context, db *sql.DB, name string, issues []ArcIssue) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM metron_arc_issues WHERE arc = ?`, name); err != nil {
		return err
	}

	for position, issue := range issues {
		if _, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO metron_arc_issues (arc, position, series, start_year, number)
VALUES (?, ?, ?, ?, ?)`, name, position, issue.Series, issue.StartYear, issue.Number); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx, `
INSERT OR REPLACE INTO metron_arcs (name, checked_at) VALUES (?, unixepoch())`, name); err != nil {
		return err
	}

	return tx.Commit()
}

// ChronologyArc is a story arc and the chronology entries it links,
// in the order of the arc.
type ChronologyArc struct {
	Name       string   `json:"name"`
	Placements []string `json:"placements"`
}

// ListChronologyArcs returns the story arcs that link at least two
// entries of a continuity.
func ListChronologyArcs(ctx context.Context, db *sql.DB, continuityID string) ([]ChronologyArc, error) {
	rows, err := db.QueryContext(ctx, `
SELECT id, series_name, COALESCE(series_start_year, 0), issue_number
FROM chronology_placements WHERE continuity_id = ?`, continuityID)
	if err != nil {
		return nil, err
	}

	placements := make(map[string]string)

	for rows.Next() {
		var id, series, number string
		var start int

		if err := rows.Scan(&id, &series, &start, &number); err != nil {
			rows.Close()
			return nil, err
		}

		placements[arcKey(series, start, number)] = id
	}

	rows.Close()

	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, `
SELECT arc, series, start_year, number FROM metron_arc_issues ORDER BY arc, position`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]ChronologyArc, 0)

	for rows.Next() {
		var arc, series, number string
		var start int

		if err := rows.Scan(&arc, &series, &start, &number); err != nil {
			return nil, err
		}

		id, ok := placements[arcKey(series, start, number)]
		if !ok {
			continue
		}

		if len(result) == 0 || result[len(result)-1].Name != arc {
			result = append(result, ChronologyArc{Name: arc})
		}

		last := &result[len(result)-1]
		last.Placements = append(last.Placements, id)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	linked := result[:0]
	for _, arc := range result {
		if len(arc.Placements) > 1 {
			linked = append(linked, arc)
		}
	}

	return linked, nil
}

// arcKey compares issues the way both sources write them, such as
// "The Flash" and "Flash" or "1,000,000" and "1000000".
func arcKey(series string, start int, number string) string {
	series = strings.ToLower(strings.TrimSpace(series))
	series = strings.TrimPrefix(series, "the ")
	number = strings.ReplaceAll(number, ",", "")

	return series + "\x00" + strconv.Itoa(start) + "\x00" + NormalizeIssueNumber(number)
}

// BookTimeline is the first entry of a comic in one continuity.
type BookTimeline struct {
	UniverseID     string `json:"universeId"`
	ContinuityID   string `json:"continuityId"`
	ContinuityName string `json:"continuityName"`
	PlacementID    string `json:"placementId"`
	Title          string `json:"title"`
}

// ListBookTimelines returns where a comic, or an issue inside it,
// stands in each continuity.
func ListBookTimelines(ctx context.Context, db *sql.DB, bookID string) ([]BookTimeline, error) {
	rows, err := db.QueryContext(ctx, `
SELECT u.universe_id, p.continuity_id, u.name, p.id, p.title
FROM chronology_placements p
JOIN universe_continuities u ON u.id = p.continuity_id
JOIN chronology_match_results r ON r.placement_id = p.id AND r.status = 'matched'
WHERE p.book_id = ?
ORDER BY u.name, p.fictional_start_year IS NULL, p.fictional_start_year,
    p.relative_order IS NULL, p.relative_order, p.id
`, bookID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]BookTimeline, 0)
	seen := make(map[string]bool)

	for rows.Next() {
		var t BookTimeline
		if err := rows.Scan(&t.UniverseID, &t.ContinuityID, &t.ContinuityName, &t.PlacementID, &t.Title); err != nil {
			return nil, err
		}

		if !seen[t.ContinuityID] {
			seen[t.ContinuityID] = true
			result = append(result, t)
		}
	}

	return result, rows.Err()
}

// TimelineIssue is a catalog issue of a timeline.
type TimelineIssue struct {
	ID        int64
	Series    string
	StartYear int
	Number    string
}

// ContinuityIssues lists the entries of a continuity in story order
// with what identifies their issue.
func ContinuityIssues(ctx context.Context, db *sql.DB, continuityID string) ([]ChronologyNode, error) {
	rows, err := db.QueryContext(ctx, `
SELECT series_name, series_start_year, issue_number, source_reference
FROM chronology_placements
WHERE continuity_id = ?
ORDER BY fictional_start_year IS NULL, fictional_start_year,
    relative_order IS NULL, relative_order, id
`, continuityID)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var nodes []ChronologyNode

	for rows.Next() {
		var node ChronologyNode
		if err := rows.Scan(&node.SeriesName, &node.SeriesStartYear, &node.IssueNumber, &node.SourceReference); err != nil {
			return nil, err
		}

		nodes = append(nodes, node)
	}

	return nodes, rows.Err()
}

// QueueTimelineIssues puts issues of a timeline behind the issues of
// the library in the Metron queue, in story order.
func QueueTimelineIssues(ctx context.Context, db *sql.DB, continuityID string, issues []TimelineIssue) (int, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}

	defer tx.Rollback()

	added := 0

	for _, issue := range issues {
		result, err := tx.ExecContext(ctx, `
INSERT OR IGNORE INTO metron_timeline_issues (gcd_id, continuity_id, series, start_year, number)
VALUES (?, ?, ?, ?, ?)`, issue.ID, continuityID, issue.Series, issue.StartYear, issue.Number)
		if err != nil {
			return 0, err
		}

		if count, _ := result.RowsAffected(); count > 0 {
			added++
		}

		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO metron_issues (gcd_id) VALUES (?)`, issue.ID); err != nil {
			return 0, err
		}
	}

	return added, tx.Commit()
}

// TimelineProgress counts the queued issues of a timeline.
type TimelineProgress struct {
	Issues  int `json:"issues"`
	Checked int `json:"checked"`
}

// GetTimelineProgress reports how far Metron got with a timeline.
func GetTimelineProgress(ctx context.Context, db *sql.DB, continuityID string) (TimelineProgress, error) {
	var p TimelineProgress

	err := db.QueryRowContext(ctx, `
SELECT COUNT(*), COALESCE(SUM(i.checked_at IS NOT NULL), 0)
FROM metron_timeline_issues t
JOIN metron_issues i ON i.gcd_id = t.gcd_id
WHERE t.continuity_id = ?`, continuityID).Scan(&p.Issues, &p.Checked)

	return p, err
}

// CoveredByArc reports whether an issue of a timeline, and not of the
// library, is already part of a known story arc, so asking Metron
// about it can be saved.
func CoveredByArc(ctx context.Context, db *sql.DB, id int64) (bool, error) {
	var found int

	err := db.QueryRowContext(ctx, `
SELECT 1
FROM metron_timeline_issues t
JOIN metron_arc_issues a ON a.series = t.series COLLATE NOCASE
    AND a.start_year = t.start_year AND a.number = t.number
WHERE t.gcd_id = ?
  AND NOT EXISTS (SELECT 1 FROM metron_issue_books b WHERE b.gcd_id = t.gcd_id)
LIMIT 1`, id).Scan(&found)

	if err == sql.ErrNoRows {
		return false, nil
	}

	return err == nil, err
}
