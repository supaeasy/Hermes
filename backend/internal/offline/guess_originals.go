package offline

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"

	"hermes/internal/database"
)

// maxGuesses bounds the list an administrator chooses from.
const maxGuesses = 30

// Why an issue may be inside a translated comic.
const (
	BasisFollows  = "follows"  // The neighbour contains the issue before.
	BasisPrecedes = "precedes" // The neighbour contains the issue after.
	BasisEstimate = "estimate" // Counted on from a neighbour further away.
	BasisTitle    = "title"    // Same title and number.
	BasisDouble   = "double"   // Same title, two originals in each issue.
)

// OriginalGuess is an original issue a translated comic may contain.
type OriginalGuess struct {
	IssueID int64  `json:"issueId"`
	Name    string `json:"name"`
	Date    string `json:"date"`
	Basis   string `json:"basis"`
	// Neighbour is the number of the comic the guess is based on.
	Neighbour string `json:"neighbour"`
	Suggested bool   `json:"suggested"`

	Comic     database.ComicReference `json:"-"`
	Collected bool                    `json:"-"`
}

// CatalogOriginals loads English issues in the given order and leaves
// out those that cannot be linked.
func (p *Provider) CatalogOriginals(ctx context.Context, ids []int64) ([]OriginalGuess, error) {
	result := make([]OriginalGuess, 0, len(ids))
	seen := make(map[int64]bool)

	for _, id := range ids {
		var seriesID int64
		var number string
		var collected bool

		err := p.db.QueryRowContext(ctx, `
SELECT s.id, i.number, COALESCE(s.publishing_format, '') LIKE '%collected edition%'
FROM issues i JOIN series s ON s.id = i.series_id
WHERE i.id = ? AND s.language_id = 25`, id).Scan(&seriesID, &number, &collected)

		if errors.Is(err, sql.ErrNoRows) {
			continue
		}

		if err != nil {
			return nil, err
		}

		issue, found, err := p.originalIssue(ctx, seriesID, number)
		if err != nil {
			return nil, err
		}

		if found && !seen[issue.IssueID] {
			seen[issue.IssueID] = true
			issue.Collected = collected
			result = append(result, issue)
		}
	}

	return result, nil
}

// originalSeriesOf returns the longest series with this title that fits,
// since foreign reprints of the same year are shorter.
func originalSeriesOf(named []originalSeries, fits func(originalSeries) bool) (best originalSeries, found bool) {
	for _, series := range named {
		if !series.collected && fits(series) && (!found || series.issues > best.issues) {
			best, found = series, true
		}
	}

	return best, found
}

// GuessOriginals lists issues a translated comic may contain, judged by
// the contents of the comics next to it and by its title. Only what
// follows from a direct neighbour is suggested.
func (p *Provider) GuessOriginals(
	ctx context.Context,
	match database.CoverMatch,
	neighbours []database.ComicContents,
) ([]OriginalGuess, error) {
	titles, err := p.titles(ctx)
	if err != nil {
		return nil, err
	}

	volume, err := strconv.Atoi(match.Number)
	if err != nil {
		volume, neighbours = 1, nil
	}

	result := make([]OriginalGuess, 0)
	seen := make(map[int64]bool)

	add := func(series originalSeries, number int, basis, neighbour string, suggested bool) error {
		issue, found, err := p.originalIssue(ctx, series.id, strconv.Itoa(number))
		if err != nil || !found || seen[issue.IssueID] || len(result) == maxGuesses {
			return err
		}

		seen[issue.IssueID] = true
		issue.Basis, issue.Neighbour, issue.Suggested = basis, neighbour, suggested
		result = append(result, issue)

		return nil
	}

	// The nearest comics before this one, else the next one after it.
	near := slices.DeleteFunc(slices.Clone(neighbours), func(n database.ComicContents) bool { return n.Number >= volume })
	slices.SortFunc(near, func(a, b database.ComicContents) int { return b.Number - a.Number })
	near = near[:min(len(near), 3)]

	if len(near) == 0 {
		for _, n := range neighbours {
			if n.Number > volume && (len(near) == 0 || n.Number < near[0].Number) {
				near = []database.ComicContents{n}
			}
		}
	}

	continued := make(map[int64]bool)

	for i, neighbour := range near {
		type run struct {
			series  originalSeries
			numbers []int
		}

		var runs []run

		for _, comic := range neighbour.Issues {
			number, err := strconv.Atoi(comic.Number)
			if err != nil || comic.NumberKind == "annual" || comic.StartYear == nil {
				continue
			}

			series, found := originalSeriesOf(titles[strings.Join(TitleTokens(comic.Series), " ")],
				func(s originalSeries) bool { return s.startYear == *comic.StartYear })
			if !found || continued[series.id] {
				continue
			}

			at := slices.IndexFunc(runs, func(r run) bool { return r.series.id == series.id })
			if at < 0 {
				at = len(runs)
				runs = append(runs, run{series: series})
			}

			runs[at].numbers = append(runs[at].numbers, number)
		}

		distance := volume - neighbour.Number
		basis := BasisEstimate

		switch {
		case i > 0:
			// The series paused after this comic and may go on now.
			distance, basis = 1, BasisFollows
		case distance == 1:
			basis = BasisFollows
		case distance == -1:
			basis = BasisPrecedes
		}

		for _, r := range runs {
			continued[r.series.id] = true

			count := len(r.numbers)
			first := slices.Max(r.numbers) + (distance-1)*count + 1

			if distance < 0 {
				first = slices.Min(r.numbers) + distance*count
			}

			for number := first; number < first+count; number++ {
				if err := add(r.series, number, basis, strconv.Itoa(neighbour.Number),
					i == 0 && basis != BasisEstimate); err != nil {
					return nil, err
				}
			}
		}
	}

	// The original series began before the translation.
	latest := 9999
	if match.StartYear != nil {
		latest = *match.StartYear
	} else if match.Year != nil {
		latest = *match.Year
	}

	for _, key := range titleKeys(match.Series) {
		var same []originalSeries

		for _, named := range titles[key] {
			if named.startYear == 0 || named.startYear > latest ||
				slices.ContainsFunc(same, func(s originalSeries) bool { return s.startYear == named.startYear }) {
				continue
			}

			if series, found := originalSeriesOf(titles[key],
				func(s originalSeries) bool { return s.startYear == named.startYear }); found {
				same = append(same, series)
			}
		}

		if len(same) == 0 {
			continue
		}

		slices.SortFunc(same, func(a, b originalSeries) int { return cmp.Compare(b.startYear, a.startYear) })

		if err := add(same[0], volume, BasisTitle, "", false); err != nil {
			return nil, err
		}

		for _, number := range []int{2*volume - 1, 2 * volume} {
			if err := add(same[0], number, BasisDouble, "", false); err != nil {
				return nil, err
			}
		}

		if len(same) > 1 {
			if err := add(same[1], volume, BasisTitle, "", false); err != nil {
				return nil, err
			}
		}

		break
	}

	return result, nil
}
