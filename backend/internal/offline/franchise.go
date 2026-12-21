package offline

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
)

// editionSuffix is added by foreign publishers to the original
// title, for example "Green Lantern Sonderband".
var editionSuffix = regexp.MustCompile(
	`(?i)\s+(?:sonderband|sonderheft|special|megaband|paperback|collection|premium)$`,
)

// ForeignFranchise returns "dc" or "marvel" for a translated
// issue, whose own publisher says nothing about its universe.
// Evidence is, in this order, the originals reprinted in the
// issue, those of the whole series, and an original series with
// the same title. The result is empty without clear evidence.
func (p *Provider) ForeignFranchise(
	ctx context.Context,
	issueID int64,
) (string, error) {
	var seriesID int64
	var title string

	err := p.db.QueryRowContext(ctx, `
SELECT s.id, s.name
FROM issues i JOIN series s ON s.id = i.series_id
WHERE i.id = ? AND s.language_id != 25
`, issueID).Scan(&seriesID, &title)

	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}

	if err != nil {
		return "", err
	}

	const originals = `
SELECT pub.name, COUNT(DISTINCT r.target_issue_id) AS n
FROM issues i
JOIN reprints r ON r.target_issue_id = i.id
JOIN issues origin ON origin.id = r.origin_issue_id
JOIN series s ON s.id = origin.series_id AND s.language_id = 25
JOIN publishers pub ON pub.id = s.publisher_id
WHERE `

	for step, evidence := range []struct {
		query string
		value any
	}{
		{originals + `i.id = ? GROUP BY pub.name`, issueID},
		{originals + `i.series_id = ? GROUP BY pub.name`, seriesID},
		{`
SELECT pub.name, COUNT(*)
FROM series s JOIN publishers pub ON pub.id = s.publisher_id
WHERE s.language_id = 25 AND s.name = ? COLLATE NOCASE
  AND pub.name IN ('DC', 'Marvel')
GROUP BY pub.name`, editionSuffix.ReplaceAllString(title, "")},
	} {
		franchise, found, err := p.majorityFranchise(
			ctx, evidence.query, evidence.value,
		)

		// Mixed reprints in one issue leave it to its series.
		if err != nil || franchise != "" || (found && step > 0) {
			return franchise, err
		}
	}

	return "", nil
}

// majorityFranchise requires more than half of all evidence to
// name the same publisher. Found reports any evidence at all.
func (p *Provider) majorityFranchise(
	ctx context.Context,
	query string,
	value any,
) (franchise string, found bool, err error) {
	rows, err := p.db.QueryContext(ctx, query, value)
	if err != nil {
		return "", false, err
	}

	defer rows.Close()

	counts := make(map[string]int)
	total := 0

	for rows.Next() {
		var publisher string
		var count int

		if err := rows.Scan(&publisher, &count); err != nil {
			return "", false, err
		}

		counts[normalizePublisher(publisher)] += count
		total += count
	}

	for _, candidate := range []string{"dc", "marvel"} {
		if counts[candidate]*2 > total {
			franchise = candidate
		}
	}

	return franchise, total > 0, rows.Err()
}
