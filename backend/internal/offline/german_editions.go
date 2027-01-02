package offline

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
)

// GermanEdition is a German comic and the original issues it reprints.
type GermanEdition struct {
	ID        int64   `json:"catalogIssueId"`
	Series    string  `json:"series"`
	StartYear *int    `json:"startYear"`
	Number    string  `json:"number"`
	Publisher string  `json:"publisher"`
	ISBN      string  `json:"isbn"`
	Date      string  `json:"date"`
	Originals []int64 `json:"originals"`
}

// germanEditions remembers the last answer. Finding it takes seconds, and the
// catalog does not change while Hermes runs.
type germanEditions struct {
	mu     sync.Mutex
	wanted string
	result []GermanEdition
}

// GermanEditions returns the German comics that reprint any of the
// issues, by the same rule as ReprintedIssues. The joins keep their
// order, since only the reprints of an edition have an index.
func (p *Provider) GermanEditions(ctx context.Context, issueIDs []int64) ([]GermanEdition, error) {
	editions := make([]GermanEdition, 0)
	if len(issueIDs) == 0 {
		return editions, nil
	}

	// The same issues come in any order.
	wanted, err := json.Marshal(slices.Compact(slices.Sorted(slices.Values(issueIDs))))
	if err != nil {
		return nil, err
	}

	last := &p.germanEditions
	last.mu.Lock()
	defer last.mu.Unlock()

	if last.wanted == string(wanted) {
		return slices.Clone(last.result), nil
	}

	rows, err := p.db.QueryContext(ctx, `
WITH stories_in AS (
    SELECT DISTINCT edition.id AS edition, origin.issue_id AS original,
        origin.id, origin.page_count AS pages
    FROM series s
    CROSS JOIN issues edition ON edition.series_id = s.id AND edition.variant_of_id IS NULL
    CROSS JOIN stories target ON target.issue_id = edition.id AND target.type_id = 19
    CROSS JOIN reprints r ON r.target_id = target.id AND TRIM(COALESCE(r.notes, '')) = ''
    CROSS JOIN stories origin ON origin.id = r.origin_id AND origin.type_id = 19
    WHERE s.language_id = 22
      AND origin.page_count > 0
      AND target.page_count >= 0.9 * origin.page_count
      AND origin.issue_id IN (SELECT value FROM json_each(?1))
), complete AS (
    SELECT edition, original
    FROM stories_in
    GROUP BY edition, original
    HAVING 2 * SUM(pages) > (
        SELECT SUM(COALESCE(st.page_count, 1000))
        FROM stories st
        WHERE st.issue_id = stories_in.original AND st.type_id = 19
    )
    UNION
    SELECT edition.id, r.origin_issue_id
    FROM series s
    CROSS JOIN issues edition ON edition.series_id = s.id AND edition.variant_of_id IS NULL
    CROSS JOIN reprints r ON r.target_issue_id = edition.id
    WHERE s.language_id = 22
      AND r.origin_id IS NULL AND +r.target_id IS NULL
      AND TRIM(COALESCE(r.notes, '')) = ''
      AND r.origin_issue_id IN (SELECT value FROM json_each(?1))
)
SELECT c.edition, c.original, s.name, s.year_began, i.number,
    COALESCE(pub.name, ''), COALESCE(i.valid_isbn, ''), COALESCE(i.key_date, '')
FROM complete c
JOIN issues i ON i.id = c.edition
JOIN series s ON s.id = i.series_id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
ORDER BY s.name COLLATE NOCASE, s.id, i.sort_code, c.edition, c.original`, string(wanted))
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	for rows.Next() {
		var edition GermanEdition
		var original int64

		if err := rows.Scan(
			&edition.ID, &original, &edition.Series, &edition.StartYear,
			&edition.Number, &edition.Publisher, &edition.ISBN, &edition.Date,
		); err != nil {
			return nil, err
		}

		if n := len(editions); n == 0 || editions[n-1].ID != edition.ID {
			editions = append(editions, edition)
		}

		current := &editions[len(editions)-1]
		current.Originals = append(current.Originals, original)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	last.wanted, last.result = string(wanted), editions

	return slices.Clone(editions), nil
}
