package offline

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"hermes/internal/database"
)

var (
	// "Spawn (1992) #1-2, 5", or "Batman / Lobo (2000)" for a one-shot.
	namedLine  = regexp.MustCompile(`^(.+?)\s*(?:\((\d{4})\))?\s*(?:#\s*(.+))?$`)
	namedPart  = regexp.MustCompile(`^#?\s*([^\s–-]+)(?:\s*[–-]\s*#?\s*(\d{1,4}))?$`)
	namedParts = regexp.MustCompile(`\s*[,;&+]\s*`)
)

// NameError tells why a line names no issue of the catalog.
type NameError string

func (e NameError) Error() string { return string(e) }

// NamedIssues finds the original issues that a person listed, one
// series per line. A line that fits no series, or series of different
// years, is a NameError. Lines that name a known issue keep it, even
// if the catalog lists it differently.
func (p *Provider) NamedIssues(
	ctx context.Context,
	text string,
	known []database.ComicReference,
) ([]database.CollectedIssue, error) {
	kept := make(map[string]database.ComicReference, len(known))
	for _, comic := range known {
		kept[NameIssue(comic)] = comic
	}

	var result []database.CollectedIssue
	seen := make(map[string]bool)

	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var issues []database.CollectedIssue

		if comic, found := kept[line]; found {
			issues = []database.CollectedIssue{{Comic: comic}}
		} else {
			var err error
			if issues, err = p.namedLine(ctx, line); err != nil {
				return nil, err
			}
		}

		for _, issue := range issues {
			if key := NameIssue(issue.Comic); !seen[key] {
				seen[key] = true
				result = append(result, issue)
			}
		}
	}

	if len(result) == 0 {
		return nil, NameError("Enter at least one issue")
	}

	return result, nil
}

// NameIssue writes an issue as NamedIssues reads it.
func NameIssue(comic database.ComicReference) string {
	name := comic.Series
	if comic.StartYear != nil {
		name += fmt.Sprintf(" (%d)", *comic.StartYear)
	}

	number := comic.Number
	if strings.EqualFold(number, "[nn]") {
		return name
	}

	if strings.HasPrefix(number, "[") && strings.HasSuffix(number, "]") {
		number = strings.Trim(number, "[]")
	}

	return name + " #" + number
}

func (p *Provider) namedLine(ctx context.Context, line string) ([]database.CollectedIssue, error) {
	match := namedLine.FindStringSubmatch(line)
	if match == nil {
		return nil, NameError(fmt.Sprintf("Unreadable line: %q", line))
	}

	year, _ := strconv.Atoi(match[2])

	// Without a number, a one-shot is meant.
	numbers := []string{"nn"}

	if match[3] != "" {
		numbers = nil

		for _, part := range namedParts.Split(strings.TrimSpace(match[3]), -1) {
			var some []string
			if m := namedPart.FindStringSubmatch(part); m != nil {
				some = issueNumbers(m[1], m[2])
			}

			if some == nil {
				return nil, NameError(fmt.Sprintf("Unreadable line: %q", line))
			}

			numbers = append(numbers, some...)
		}
	}

	titles, err := p.titles(ctx)
	if err != nil {
		return nil, err
	}

	type candidate struct {
		series originalSeries
		issues []database.CollectedIssue
	}

	named := titles[publishedTitle(match[1])]

	var found []candidate
	unnumbered := false

	for _, series := range named {
		if year != 0 && series.startYear != year {
			continue
		}

		if match[3] == "" && series.issues != 1 {
			unnumbered = true
			continue
		}

		issues, err := p.numberedIssues(ctx, series.id, numbers)
		if err != nil {
			return nil, err
		}

		if issues != nil {
			found = append(found, candidate{series, issues})
		}
	}

	// Collected editions share the title and year of their originals.
	if originals := slices.DeleteFunc(slices.Clone(found), func(c candidate) bool {
		return c.series.collected
	}); len(originals) > 0 {
		found = originals
	}

	// Of series that began in the same year, foreign reprints are shorter.
	largest := func(a, b originalSeries) int { return b.issues - a.issues }
	slices.SortStableFunc(found, func(a, b candidate) int { return largest(a.series, b.series) })

	switch {
	case len(found) == 1, len(found) > 1 && year != 0:
		return found[0].issues, nil
	case len(found) > 1:
		var series []originalSeries
		for _, c := range found {
			series = append(series, c.series)
		}

		return nil, NameError(fmt.Sprintf("Several series fit %q. Add the start year: %s", line, startYears(series)))
	case unnumbered:
		return nil, NameError(fmt.Sprintf("Add the issue numbers to %q, such as #1-2", line))
	case len(named) > 0:
		named = slices.Clone(named)
		slices.SortStableFunc(named, largest)

		return nil, NameError(fmt.Sprintf("The catalog does not list %q. Series with this title began in: %s", line, startYears(named)))
	}

	return nil, NameError(fmt.Sprintf("The catalog has no series for %q", line))
}

// numberedIssues returns the issues of a series if it has all numbers.
func (p *Provider) numberedIssues(ctx context.Context, seriesID int64, numbers []string) ([]database.CollectedIssue, error) {
	var issues []database.CollectedIssue

	for _, number := range numbers {
		if short := strings.TrimLeft(number, "0"); short != "" && short[0] != '.' {
			number = short
		}

		// The catalog puts numbers that are not printed in brackets.
		variants := []string{number, "[" + number + "]"}
		if number == "nn" {
			variants = []string{"[nn]", "1", "[1]"}
		}

		found := false

		for _, variant := range variants {
			issue, ok, err := p.originalIssue(ctx, seriesID, variant)
			if err != nil {
				return nil, err
			}

			if ok {
				issues = append(issues, database.CollectedIssue{Comic: issue.Comic, CatalogID: issue.IssueID})
				found = true

				break
			}
		}

		if !found {
			return nil, nil
		}
	}

	return issues, nil
}

// startYears lists the start years of the largest series.
func startYears(series []originalSeries) string {
	var years []string

	for _, s := range series {
		if year := strconv.Itoa(s.startYear); s.startYear != 0 && !slices.Contains(years, year) && len(years) < 6 {
			years = append(years, year)
		}
	}

	return strings.Join(years, ", ")
}
