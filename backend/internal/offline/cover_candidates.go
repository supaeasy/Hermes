package offline

import (
	"context"
	"regexp"
	"strings"
)

// CoverCandidate is a catalog issue that could be the one in
// a local archive, judging by series title and number only.
type CoverCandidate struct {
	IssueID     int64
	SeriesID    int64
	Series      string
	Publisher   string
	Number      string
	Date        string
	StartYear   *int
	Language    string
	ExtraTokens int
}

var (
	titleToken = regexp.MustCompile(`[a-z0-9]+`)

	// Archive names spell umlauts either way.
	titleFold = strings.NewReplacer(
		"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss",
		"a\u0308", "ae", "o\u0308", "oe", "u\u0308", "ue",
		"é", "e", "è", "e", "ê", "e", "à", "a", "ç", "c",
		".", "", "'", "", "\u2019", "",
	)
	likeUmlaut = strings.NewReplacer("ae", "%", "oe", "%", "ue", "%", "ss", "%")

	titleStopwords = map[string]bool{
		"the": true, "and": true, "of": true,
		"der": true, "die": true, "das": true, "und": true,
	}
)

// TitleTokens splits a series title into comparable words.
func TitleTokens(title string) []string {
	var result []string

	for _, token := range titleToken.FindAllString(
		titleFold.Replace(strings.ToLower(title)), -1,
	) {
		if !titleStopwords[token] {
			result = append(result, token)
		}
	}

	return result
}

// FindCoverCandidates lists issues with this number in every
// series whose title contains all given words. Without a number
// it lists one-shots, that is series with a single issue.
func (p *Provider) FindCoverCandidates(
	ctx context.Context,
	tokens []string,
	number string,
) ([]CoverCandidate, error) {
	if len(tokens) == 0 || len(tokens) > 30 {
		return nil, nil
	}

	// CROSS JOIN keeps the small series table as the outer loop.
	query := `
SELECT i.id, s.id, s.name, COALESCE(pub.name, ''), i.number,
    COALESCE(i.key_date, ''), s.year_began,
    CASE s.language_id WHEN 25 THEN 'en' WHEN 22 THEN 'de' ELSE '' END
FROM series s
CROSS JOIN issues i ON i.series_id = s.id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE i.variant_of_id IS NULL`

	var args []any

	if number != "" {
		query += " AND i.number = ?"
		args = append(args, number)
	} else {
		query += ` AND NOT EXISTS (
    SELECT 1 FROM issues other
    WHERE other.series_id = s.id AND other.id != i.id
      AND other.variant_of_id IS NULL)`
	}

	for _, token := range tokens {
		query += " AND s.name LIKE ?"
		args = append(args, "%"+likeUmlaut.Replace(token)+"%")
	}

	rows, err := p.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var result []CoverCandidate

	for rows.Next() {
		var c CoverCandidate

		if err := rows.Scan(
			&c.IssueID, &c.SeriesID, &c.Series, &c.Publisher,
			&c.Number, &c.Date, &c.StartYear, &c.Language,
		); err != nil {
			return nil, err
		}

		words := make(map[string]bool)
		for _, token := range TitleTokens(c.Series) {
			words[token] = true
		}

		c.ExtraTokens = len(words)
		complete := true
		seen := make(map[string]bool)

		for _, token := range tokens {
			complete = complete && words[token]
			if !seen[token] {
				seen[token] = true
				c.ExtraTokens--
			}
		}

		if complete {
			result = append(result, c)
		}
	}

	return result, rows.Err()
}
