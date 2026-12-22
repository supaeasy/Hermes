package offline

import (
	"context"
	"regexp"
	"slices"
	"strconv"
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
	// Only similar issues have a title and miss tokens.
	Title         string
	MissingTokens int
}

// maxSimilarSeries bounds the series whose issues are looked at.
const maxSimilarSeries = 400

// foldedName drops the marks from a series name that TitleTokens drops,
// so "Worlds Finest" finds "World's Finest".
const foldedName = `replace(replace(replace(s.name, '''', ''), '’', ''), '.', '')`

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
		query += " AND " + foldedName + " LIKE ?"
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

// CandidateIssue returns one catalog issue, or sql.ErrNoRows.
func (p *Provider) CandidateIssue(ctx context.Context, issueID int64) (CoverCandidate, error) {
	c := CoverCandidate{IssueID: issueID}

	err := p.db.QueryRowContext(ctx, `
SELECT s.id, s.name, COALESCE(pub.name, ''), i.number, COALESCE(i.key_date, ''), s.year_began,
    CASE s.language_id WHEN 25 THEN 'en' WHEN 22 THEN 'de' ELSE '' END, i.title
FROM issues i
JOIN series s ON s.id = i.series_id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE i.id = ?`, issueID).Scan(
		&c.SeriesID, &c.Series, &c.Publisher, &c.Number, &c.Date, &c.StartYear, &c.Language, &c.Title,
	)

	return c, err
}

// FindSimilarIssues lists issues with one of the numbers in the series
// that share most words with the tokens. Without a number it lists
// one-shots and issues whose own title has some of the words.
func (p *Provider) FindSimilarIssues(ctx context.Context, tokens, numbers []string) ([]CoverCandidate, error) {
	if len(tokens) == 0 || len(tokens) > 30 {
		return nil, nil
	}

	type similar struct {
		id      int64
		missing []string
		extra   int
		cost    int
	}

	var args []any
	for _, token := range tokens {
		args = append(args, "%"+likeUmlaut.Replace(token)+"%")
	}

	rows, err := p.db.QueryContext(ctx, `SELECT s.id, s.name FROM series s WHERE `+
		strings.Repeat(foldedName+" LIKE ? OR ", len(tokens)-1)+foldedName+" LIKE ?", args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var series []similar

	for rows.Next() {
		var s similar
		var name string

		if err := rows.Scan(&s.id, &name); err != nil {
			return nil, err
		}

		words := TitleTokens(name)

		for _, token := range tokens {
			if !slices.Contains(words, token) {
				s.missing = append(s.missing, token)
			}
		}

		for i, word := range words {
			if !slices.Contains(tokens, word) && !slices.Contains(words[:i], word) {
				s.extra++
			}
		}

		if len(s.missing) < len(tokens) {
			s.cost = 4*len(s.missing) + 3*min(s.extra, 3)
			series = append(series, s)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows.Close()

	slices.SortStableFunc(series, func(a, b similar) int { return a.cost - b.cost })
	series = series[:min(len(series), maxSimilarSeries)]

	byID := make(map[int64]similar, len(series))
	ids := make([]string, len(series))

	for i, s := range series {
		byID[s.id] = s
		ids[i] = strconv.FormatInt(s.id, 10)
	}

	const oneShot = `(SELECT COUNT(*) FROM issues other
    WHERE other.series_id = s.id AND other.variant_of_id IS NULL) = 1`

	condition := `(i.title != '' OR ` + oneShot + `)`
	args = nil

	if len(numbers) > 0 {
		condition = `trim(i.number, '[]') IN (?` + strings.Repeat(", ?", len(numbers)-1) + `)`
		for _, number := range numbers {
			args = append(args, number)
		}
	}

	rows, err = p.db.QueryContext(ctx, `
SELECT i.id, s.id, s.name, COALESCE(pub.name, ''), i.number, COALESCE(i.key_date, ''), s.year_began,
    CASE s.language_id WHEN 25 THEN 'en' WHEN 22 THEN 'de' ELSE '' END, i.title, `+oneShot+`
FROM issues i
JOIN series s ON s.id = i.series_id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE i.series_id IN (`+strings.Join(ids, ", ")+`) AND i.variant_of_id IS NULL AND `+condition, args...)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var result []CoverCandidate

	for rows.Next() {
		var c CoverCandidate
		var single bool

		if err := rows.Scan(
			&c.IssueID, &c.SeriesID, &c.Series, &c.Publisher, &c.Number,
			&c.Date, &c.StartYear, &c.Language, &c.Title, &single,
		); err != nil {
			return nil, err
		}

		s := byID[c.SeriesID]
		words := TitleTokens(c.Title)
		c.ExtraTokens = s.extra

		for _, token := range s.missing {
			if !slices.Contains(words, token) {
				c.MissingTokens++
			}
		}

		if len(numbers) > 0 || single || c.MissingTokens < len(s.missing) {
			result = append(result, c)
		}
	}

	return result, rows.Err()
}
