package database

import (
	"context"
	"database/sql"
	"strings"
)

// SeriesWithBooks lists the series that have available comics.
func SeriesWithBooks(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
SELECT DISTINCT sb.series_id
FROM series_books sb
JOIN books b ON b.id = sb.book_id AND b.available = 1
ORDER BY sb.series_id`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var ids []string

	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		ids = append(ids, id)
	}

	return ids, rows.Err()
}

// ArcGap is a story arc with issues in the library and issues that
// neither a comic nor a collection holds.
type ArcGap struct {
	Name    string
	Total   int
	Missing []ArcIssue
}

// ListArcGaps returns the arcs that the library has only in part.
func ListArcGaps(db *sql.DB) ([]ArcGap, error) {
	arcs, err := loadStoryArcs(db)
	if err != nil {
		return nil, err
	}

	var gaps []ArcGap

	for key, issues := range arcs.lists {
		gap := ArcGap{Name: strings.TrimSpace(arcs.names[key]), Total: len(issues)}

		for _, issue := range issues {
			if len(arcs.holders[arcKey(issue.Series, issue.StartYear, issue.Number)]) == 0 {
				gap.Missing = append(gap.Missing, issue)
			}
		}

		if len(gap.Missing) > 0 && len(gap.Missing) < gap.Total {
			gaps = append(gaps, gap)
		}
	}

	return gaps, nil
}
