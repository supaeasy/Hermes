package offline

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// IssueByTitle returns the English catalog issue with this series title,
// start year and number. It answers only when exactly one issue fits,
// so covers are never shown for a guess.
func (p *Provider) IssueByTitle(ctx context.Context, series string, startYear int, number string) (int64, error) {
	number = strings.TrimSpace(number)
	if startYear == 0 || number == "" {
		return 0, nil
	}

	titles, err := p.titles(ctx)
	if err != nil {
		return 0, err
	}

	var found int64

	for _, s := range titles[strings.Join(TitleTokens(series), " ")] {
		if s.startYear != startYear {
			continue
		}

		rows, err := p.db.QueryContext(ctx, `
SELECT id FROM issues
WHERE series_id = ? AND number = ? AND variant_of_id IS NULL
LIMIT 2`, s.id, number)
		if err != nil {
			return 0, err
		}

		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return 0, err
			}

			if found != 0 {
				rows.Close()
				return 0, nil
			}

			found = id
		}

		rows.Close()

		if err := rows.Err(); err != nil {
			return 0, err
		}
	}

	return found, nil
}

// IssueDates returns the publication dates that the catalog knows.
func (p *Provider) IssueDates(ctx context.Context, issueIDs []int64) (map[int64]string, error) {
	wanted, err := json.Marshal(issueIDs)
	if err != nil {
		return nil, err
	}

	rows, err := p.db.QueryContext(ctx, `
SELECT id, key_date FROM issues
WHERE id IN (SELECT value FROM json_each(?)) AND key_date != ''`, string(wanted))
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	dates := make(map[int64]string)

	for rows.Next() {
		var id int64
		var date string

		if err := rows.Scan(&id, &date); err != nil {
			return nil, err
		}

		dates[id] = date
	}

	return dates, rows.Err()
}

// IssueReference parses links such as https://www.comics.org/issue/42/.
func IssueReference(reference string) int64 {
	const prefix = "https://www.comics.org/issue/"

	if !strings.HasPrefix(reference, prefix) {
		return 0
	}

	id, err := strconv.ParseInt(strings.Trim(reference[len(prefix):], "/"), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}

	return id
}

// CatalogSeries describes a series of the catalog.
type CatalogSeries struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Publisher string `json:"publisher"`
	StartYear *int   `json:"startYear"`
	Language  string `json:"language"`
}

// CatalogIssue is one issue of a catalog series.
type CatalogIssue struct {
	ID     int64  `json:"catalogIssueId"`
	Number string `json:"number"`
	Title  string `json:"title"`
	Date   string `json:"date"`
	ISBN   string `json:"isbn"`
}

// SeriesIssues lists the series of an issue and all its issues in
// publication order, without variants.
func (p *Provider) SeriesIssues(ctx context.Context, issueID int64) (CatalogSeries, []CatalogIssue, error) {
	var series CatalogSeries

	if err := p.db.QueryRowContext(ctx, `
SELECT s.id, s.name, COALESCE(pub.name, ''), s.year_began,
    CASE s.language_id WHEN 25 THEN 'en' WHEN 22 THEN 'de' ELSE '' END
FROM issues i
JOIN series s ON s.id = i.series_id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE i.id = ?`, issueID).Scan(
		&series.ID, &series.Name, &series.Publisher, &series.StartYear, &series.Language,
	); err != nil {
		return series, nil, err
	}

	rows, err := p.db.QueryContext(ctx, `
SELECT id, number, title, COALESCE(key_date, ''), COALESCE(valid_isbn, '')
FROM issues
WHERE series_id = ? AND variant_of_id IS NULL
ORDER BY sort_code, id`, series.ID)
	if err != nil {
		return series, nil, err
	}

	defer rows.Close()

	var issues []CatalogIssue

	for rows.Next() {
		var issue CatalogIssue
		if err := rows.Scan(&issue.ID, &issue.Number, &issue.Title, &issue.Date, &issue.ISBN); err != nil {
			return series, nil, err
		}

		issues = append(issues, issue)
	}

	return series, issues, rows.Err()
}
