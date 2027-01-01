package offline

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"hermes/internal/database"
)

// maxIssueRange bounds collections described as "#51-62".
const maxIssueRange = 100

// originalSeries is an English series found by its title.
type originalSeries struct {
	id        int64
	startYear int
	issues    int

	// collected editions share titles and dates with the issues they
	// reprint, but are not originals.
	collected bool
}

// originalTitles maps the words of a title to its series.
type originalTitles struct {
	mu     sync.Mutex
	series map[string][]originalSeries
}

var (
	contentsNumber     = regexp.MustCompile(`(?:^|[\s#(]|\p{Lu})(\d{1,4}(?:\.\d)?)(?:$|[\s:,.;()°\-–])`)
	contentsDate       = regexp.MustCompile(`(\p{L}+)[^\p{L}\p{N}\n]{0,3}((?:19|20)\d\d)\b`)
	contentsRange      = regexp.MustCompile(`#\s*(\d{1,4})\s*[-–]\s*#?\s*(\d{1,4})`)
	contentsLastNumber = regexp.MustCompile(`\d\s*$`)
	contentsProse      = regexp.MustCompile(`(?:^|\s)\p{Ll}{4,}\b`)
	contentsDateLine   = regexp.MustCompile(`^\P{L}*\p{L}+\.?\s*(?:19|20)\d\d\P{L}*$`)
	contentsPhrase     = regexp.MustCompile(`(?i)originally published|magazine form|originalausgabe|us-ausgabe|us-heft`)

	contentsMonths = map[string]int{
		"januar": 1, "january": 1, "februar": 2, "february": 2,
		"märz": 3, "marz": 3, "march": 3, "april": 4, "mai": 5, "may": 5,
		"juni": 6, "june": 6, "juli": 7, "july": 7, "august": 8,
		"september": 9, "oktober": 10, "october": 10,
		"november": 11, "dezember": 12, "december": 12,
	}
)

// titleKeys returns the words directly before a number, longest
// first, as keys of the title index.
func titleKeys(text string) []string {
	tokens := TitleTokens(text)

	for len(tokens) > 0 && (tokens[len(tokens)-1] == "nr" || tokens[len(tokens)-1] == "no") {
		tokens = tokens[:len(tokens)-1]
	}

	tokens = tokens[max(0, len(tokens)-8):]
	result := make([]string, 0, len(tokens))

	for i := range tokens {
		result = append(result, strings.Join(tokens[i:], " "))
	}

	return result
}

// listsIssue tells a table of contents from a sentence that
// mentions an issue: "Green Lantern 8" may only be followed by a
// story title after a colon or by another issue.
func listsIssue(rest string) bool {
	// "In DC Comics Presents #26 (Oktober" goes on in the next line.
	if strings.Contains(rest, "(") && !strings.Contains(rest, ")") {
		return false
	}

	return strings.HasPrefix(strings.TrimSpace(rest), ":") ||
		len(TitleTokens(rest)) <= 1 ||
		contentsLastNumber.MatchString(rest)
}

// afterSentence drops everything up to the last ordinary word,
// since titles are capitalised.
func afterSentence(text string) string {
	if words := contentsProse.FindAllStringIndex(text, -1); words != nil {
		return text[words[len(words)-1][1]:]
	}

	return text
}

func (p *Provider) titles(ctx context.Context) (map[string][]originalSeries, error) {
	index := &p.originals

	index.mu.Lock()
	defer index.mu.Unlock()

	if index.series != nil {
		return index.series, nil
	}

	rows, err := p.db.QueryContext(ctx, `
SELECT s.id, s.name, COALESCE(s.year_began, 0), COUNT(i.id),
    COALESCE(s.publishing_format, '') LIKE '%collected edition%'
FROM series s JOIN issues i ON i.series_id = s.id AND i.variant_of_id IS NULL
WHERE s.language_id = 25
GROUP BY s.id`)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	series := make(map[string][]originalSeries)

	for rows.Next() {
		var s originalSeries
		var name string

		if err := rows.Scan(&s.id, &name, &s.startYear, &s.issues, &s.collected); err != nil {
			return nil, err
		}

		if key := strings.Join(TitleTokens(name), " "); key != "" {
			series[key] = append(series[key], s)
		}
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	index.series = series

	return series, nil
}

// original loads one issue as a reference to a comic. Month is
// zero when the catalog has no complete date.
func (p *Provider) original(
	ctx context.Context,
	seriesID int64,
	number string,
) (comic database.ComicReference, month int, found bool, err error) {
	issue, found, err := p.originalIssue(ctx, seriesID, number)

	if issue.Comic.PublicationYear != nil && len(issue.Date) >= 7 {
		month, _ = strconv.Atoi(issue.Date[5:7])
	}

	return issue.Comic, month, found, err
}

// originalIssue loads one issue. It is found only with a start year,
// which its identity needs.
func (p *Provider) originalIssue(
	ctx context.Context,
	seriesID int64,
	number string,
) (issue OriginalGuess, found bool, err error) {
	rows, err := p.db.QueryContext(ctx, `
SELECT i.id, s.name, i.number, COALESCE(pub.name, ''), s.year_began, COALESCE(i.key_date, '')
FROM issues i
JOIN series s ON s.id = i.series_id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE i.series_id = ? AND i.number = ? AND i.variant_of_id IS NULL
ORDER BY i.id LIMIT 1`, seriesID, number)

	if err != nil {
		return issue, false, err
	}

	defer rows.Close()

	if !rows.Next() {
		return issue, false, rows.Err()
	}

	comic := &issue.Comic

	if err := rows.Scan(
		&issue.IssueID, &comic.Series, &comic.Number, &comic.Publisher,
		&comic.StartYear, &issue.Date,
	); err != nil {
		return issue, false, err
	}

	comic.NumberKind = "issue"
	if strings.HasSuffix(normalizeText(comic.Series), " annual") {
		comic.NumberKind = "annual"
	}

	if year := editionYear(issue.Date); year > 0 {
		comic.PublicationYear = &year
	}

	issue.Name = NameIssue(*comic)

	return issue, comic.StartYear != nil, nil
}

// FindOriginals reads which original issues a translated comic
// contains according to its printed contents page.
//
// Title, number and month of publication must all agree with the
// catalog, so misread text does not produce wrong issues.
//
// Dated lists those with their own date next to them, as in a table of
// contents but not in an advertisement. Complete reports that they are
// all, and that no date stands without an issue.
func (p *Provider) FindOriginals(
	ctx context.Context,
	text string,
) (result, dated []database.CollectedIssue, complete bool, err error) {
	titles, err := p.titles(ctx)
	if err != nil {
		return nil, nil, false, err
	}

	dates := printedDates(text)
	around := monthsAround(dates)

	// The value tells whether the date is next to the issue.
	seen := make(map[string]bool)
	// The issues whose own month is on the page.
	listed := make(map[string]bool)
	// The months printed next to an issue.
	explained := make(map[int]bool)

	key := func(comic database.ComicReference) string {
		return comic.Series + "\x00" + comic.Number + "\x00" + strconv.Itoa(*comic.StartYear)
	}

	add := func(comic database.ComicReference, dated bool) {
		if _, found := seen[key(comic)]; !found {
			result = append(result, database.CollectedIssue{Comic: comic})
		}

		seen[key(comic)] = seen[key(comic)] || dated
	}

	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}

	for i, line := range lines {
		// Long titles start in the line before.
		previous, next := "", ""
		if i > 0 {
			previous = lines[i-1] + " "
		}
		// Scraps of pictures may stand between an issue and its date.
		for _, line := range lines[min(i+1, len(lines)):min(i+5, len(lines))] {
			if next = line; contentsDate.MatchString(line) {
				break
			}
		}

		for _, match := range contentsNumber.FindAllStringSubmatchIndex(line, -1) {
			number := strings.TrimLeft(line[match[2]:match[3]], "0")
			if number == "" || number[0] == '.' {
				number = "0" + number
			}

			if !listsIssue(line[match[3]:]) {
				continue
			}

			keys := titleKeys(afterSentence(previous + line[:match[2]]))

			comics, err := p.datedOriginals(ctx, titles, keys, number, around)
			if err != nil {
				return nil, nil, false, err
			}

			if len(comics) == 0 {
				continue
			}

			nextTo := printedDates(line[match[3]:] + "\n" + next)

			near, err := p.datedOriginals(ctx, titles, keys, number, monthsAround(nextTo))
			if err != nil {
				return nil, nil, false, err
			}

			exact, err := p.datedOriginals(ctx, titles, keys, number, dates)
			if err != nil {
				return nil, nil, false, err
			}

			among := func(comics []database.ComicReference, comic database.ComicReference) bool {
				return slices.ContainsFunc(comics, func(c database.ComicReference) bool {
					return c.Series == comic.Series && *c.StartYear == *comic.StartYear
				})
			}

			whole := len(titleKeys(afterSentence(line[:match[2]])))
			if whole == 0 {
				whole = len(titleKeys(afterSentence(previous)))
			}

			for _, comic := range comics {
				dated := among(near, comic)

				// Without a date in the catalog, the story "Running Wild"
				// would be an issue of Wild!.
				if comic.PublicationYear == nil && (!dated || len(TitleTokens(comic.Series)) < whole) {
					continue
				}

				add(comic, dated)

				if dated || among(exact, comic) || len(TitleTokens(comic.Series)) >= whole {
					listed[key(comic)] = true
				}

				if dated {
					maps.Copy(explained, nextTo)
				}
			}
		}
	}

	lost, err := p.lostNumbers(ctx, titles, lines, result, explained)
	if err != nil {
		return nil, nil, false, err
	}

	for _, comic := range lost {
		add(comic, true)
		listed[key(comic)] = true
	}

	// "Green Arrow 2" may be the end of "Convergence Green Arrow 2". One
	// without a date in the catalog may be any other part of it.
	result = slices.DeleteFunc(slices.Clone(result), func(issue database.CollectedIssue) bool {
		title := strings.Join(TitleTokens(issue.Comic.Series), " ")

		return slices.ContainsFunc(result, func(other database.CollectedIssue) bool {
			longer := strings.Join(TitleTokens(other.Comic.Series), " ")

			return other.Comic.Number == issue.Comic.Number && (strings.HasSuffix(longer, " "+title) ||
				issue.Comic.PublicationYear == nil && other.Comic.PublicationYear != nil && strings.Contains(longer, title))
		})
	})

	// Next to issues with a date, one without may only be mentioned, such
	// as the one whose cover was used. Its month or its title alone must
	// be printed.
	if slices.ContainsFunc(result, func(issue database.CollectedIssue) bool { return seen[key(issue.Comic)] }) {
		result = slices.DeleteFunc(result, func(issue database.CollectedIssue) bool { return !listed[key(issue.Comic)] })
	}

	if len(result) > 0 || !contentsPhrase.MatchString(text) {
		for _, issue := range result {
			if seen[key(issue.Comic)] {
				dated = append(dated, issue)
			}
		}

		complete = len(dated) > 0 && len(dated) == len(result)

		for _, line := range lines {
			if !contentsDateLine.MatchString(line) {
				continue
			}

			for month := range printedDates(line) {
				complete = complete && explained[month]
			}
		}

		return result, dated, complete, nil
	}

	// Without dates only an imprint such as "originally published
	// in magazine form as Spawn #51-62" remains.
	for _, match := range contentsRange.FindAllStringSubmatchIndex(text, -1) {
		first, _ := strconv.Atoi(text[match[2]:match[3]])
		last, _ := strconv.Atoi(text[match[4]:match[5]])

		issues, err := p.IssueRange(ctx, text[max(0, match[0]-200):match[0]], 0, first, last)
		if err != nil {
			return nil, nil, false, err
		}

		for _, issue := range issues {
			add(issue.Comic, false)
		}
	}

	return result, nil, false, nil
}

// lostNumbers finds issues by the month below their title. Text
// recognition often loses the end of a line, as in "Superman/Batma",
// and one-shots have no number. Apart from one-shots, only series that
// the page names elsewhere count, and only months that are not next to
// another issue. It adds the months of the issues to explained.
func (p *Provider) lostNumbers(
	ctx context.Context,
	titles map[string][]originalSeries,
	lines []string,
	named []database.CollectedIssue,
	explained map[int]bool,
) ([]database.ComicReference, error) {
	var result []database.ComicReference

	for i, line := range lines {
		if i == 0 || !contentsDateLine.MatchString(line) {
			continue
		}

		title := strings.Join(TitleTokens(lines[i-1]), " ")

		// A number that fits no issue is the one of the translation, as in
		// "SPAWN N°36". "Green Lantern" is no cut "Green Lantern Corps".
		cut := func(name string) bool {
			return !strings.ContainsAny(title, "0123456789") &&
				(titles[title] == nil || title == name) && cutTitle(title, name)
		}

		for month := range printedDates(line) {
			for _, series := range titles[title] {
				if series.issues != 1 || series.collected || !strings.Contains(title, " ") {
					continue
				}

				comic, found, err := p.issueOfMonth(ctx, series.id, month)
				if err != nil {
					return nil, err
				}

				if found {
					explained[month] = true
					result = append(result, comic)
				}
			}

			for _, issue := range named {
				name := strings.Join(TitleTokens(issue.Comic.Series), " ")

				if explained[month] || !cut(name) {
					continue
				}

				for _, series := range titles[name] {
					if series.startYear != *issue.Comic.StartYear || series.collected {
						continue
					}

					comic, found, err := p.issueOfMonth(ctx, series.id, month)
					if err != nil {
						return nil, err
					}

					if found {
						explained[month] = true
						result = append(result, comic)
					}
				}
			}
		}
	}

	return result, nil
}

// cutTitle reports whether a text is the beginning or the end of a
// title, apart from the spaces and a misread number.
func cutTitle(line, title string) bool {
	line, title = strings.ReplaceAll(line, " ", ""), strings.ReplaceAll(title, " ", "")

	common := 0
	for common < min(len(line), len(title)) && line[common] == title[common] {
		common++
	}

	return len(line) >= 8 && strings.HasSuffix(title, line) ||
		len(line) <= len(title)+3 && common > 0 &&
			(common == len(title) || common >= 8 && 3*common >= 2*len(title))
}

// issueOfMonth returns the only issue of a series that appeared in a
// month, counted since year zero.
func (p *Provider) issueOfMonth(ctx context.Context, seriesID int64, month int) (database.ComicReference, bool, error) {
	var number string
	var count int

	err := p.db.QueryRowContext(ctx, `
SELECT COALESCE(MIN(number), ''), COUNT(*) FROM issues
WHERE series_id = ? AND variant_of_id IS NULL AND key_date LIKE ? || '%'`,
		seriesID, catalogMonth(month),
	).Scan(&number, &count)

	if err != nil || count != 1 {
		return database.ComicReference{}, false, err
	}

	comic, _, found, err := p.original(ctx, seriesID, number)

	return comic, found, err
}

// printedDates returns the months named in text, counted since year
// zero.
func printedDates(text string) map[int]bool {
	dates := make(map[int]bool)

	for _, match := range contentsDate.FindAllStringSubmatch(text, -1) {
		name := strings.ToLower(match[1])
		month := contentsMonths[name]

		if month == 0 && len(name) > 4 {
			for known, number := range contentsMonths {
				if oneLetterApart(known, name) {
					month = number
				}
			}
		}

		if month > 0 {
			year, _ := strconv.Atoi(match[2])
			dates[year*12+month] = true
		}
	}

	return dates
}

// monthsAround adds the months before and after, since cover dates and
// on-sale dates differ by a month.
func monthsAround(dates map[int]bool) map[int]bool {
	result := make(map[int]bool, 3*len(dates))
	for date := range dates {
		result[date-1], result[date], result[date+1] = true, true, true
	}

	return result
}

// datedOriginals returns the issues with the longest matching
// title that appeared in one of the given months.
func (p *Provider) datedOriginals(
	ctx context.Context,
	titles map[string][]originalSeries,
	keys []string,
	number string,
	dates map[int]bool,
) ([]database.ComicReference, error) {
	for _, key := range keys {
		var result []database.ComicReference

		for _, series := range titles[key] {
			if series.collected {
				continue
			}

			comic, month, found, err := p.original(ctx, series.id, number)
			if err != nil {
				return nil, err
			}

			if !found {
				continue
			}

			if comic.PublicationYear == nil {
				found, err = p.fitsBetween(ctx, series.id, number, series.startYear, dates)
				if err != nil {
					return nil, err
				}
			} else {
				found = month > 0 && dates[*comic.PublicationYear*12+month]
			}

			if found {
				result = append(result, comic)
			}
		}

		if len(result) > 0 {
			return result, nil
		}
	}

	return nil, nil
}

// fitsBetween checks an issue without a date in the catalog by the
// dates of the issues before and after it.
func (p *Provider) fitsBetween(
	ctx context.Context,
	seriesID int64,
	number string,
	startYear int,
	dates map[int]bool,
) (bool, error) {
	n, err := strconv.Atoi(number)
	if err != nil {
		return false, nil
	}

	var before, after string

	err = p.db.QueryRowContext(ctx, `
SELECT COALESCE(MAX(CASE WHEN n < ?2 THEN month END), ''), COALESCE(MIN(CASE WHEN n > ?2 THEN month END), '')
FROM (
    SELECT CAST(number AS INTEGER) AS n, substr(key_date, 1, 7) AS month
    FROM issues WHERE series_id = ?1 AND variant_of_id IS NULL AND key_date != ''
) WHERE n BETWEEN ?2 - 12 AND ?2 + 12`, seriesID, n).Scan(&before, &after)

	if err != nil || before == "" && after == "" {
		return false, err
	}

	for date := range dates {
		year, month := (date-1)/12, catalogMonth(date)

		if year >= startYear && month >= before && (after == "" || month <= after) {
			return true, nil
		}
	}

	return false, nil
}

// catalogMonth writes a month counted since year zero as the catalog
// does.
func catalogMonth(month int) string {
	return fmt.Sprintf("%04d-%02d", (month-1)/12, (month-1)%12+1)
}

// IssueRange returns consecutive issues of the series named at
// the end of the text. Without a start year the series must be
// several times longer than others with the same title.
func (p *Provider) IssueRange(
	ctx context.Context,
	text string,
	startYear, first, last int,
) ([]database.CollectedIssue, error) {
	if first > last || last-first >= maxIssueRange {
		return nil, nil
	}

	titles, err := p.titles(ctx)
	if err != nil {
		return nil, err
	}

	for _, key := range titleKeys(text) {
		var best []database.CollectedIssue
		size, second := 0, 0

		for _, series := range titles[key] {
			if startYear != 0 && series.startYear != startYear {
				continue
			}

			var issues []database.CollectedIssue

			for n := first; n <= last; n++ {
				comic, _, found, err := p.original(ctx, series.id, strconv.Itoa(n))
				if err != nil {
					return nil, err
				}

				if !found {
					break
				}

				issues = append(issues, database.CollectedIssue{Comic: comic})
			}

			if len(issues) != last-first+1 {
				continue
			}

			if series.issues > size {
				best, size, second = issues, series.issues, size
			} else {
				second = max(second, series.issues)
			}
		}

		if best != nil {
			if startYear == 0 && second*3 > size {
				return nil, nil
			}

			return best, nil
		}
	}

	return nil, nil
}
