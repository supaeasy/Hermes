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

// arcKey compares series names the way both sources write them.
func arcKey(series string, start int, number string) string {
	series = strings.ToLower(strings.TrimSpace(series))
	series = strings.TrimPrefix(series, "the ")

	return series + "\x00" + strconv.Itoa(start) + "\x00" + NormalizeIssueNumber(number)
}
