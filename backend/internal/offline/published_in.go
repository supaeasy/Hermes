package offline

import (
	"context"
	"maps"
	"regexp"
	"strconv"
	"strings"

	"hermes/internal/database"
)

var (
	// "Originally published in the US in single magazine form in
	// BATMAN #21-22, THE FLASH #21-22." as US and translated editions print
	// it, and "Reprints US-Flash #151 „Territorealis“ & #152 (all 1999)."
	// in the imprint of Dino comics.
	publishedIn = regexp.MustCompile(
		`(?i)(?:originally\s+published\s+(?:in\s+the\s+u\.?\s?s\.?\s+)?(?:in\s+)?(?:single\s+magazine\s+form\s+)?(?:in|as)|\breprints?(?:\s+(?:of|from))?)\s+(.{1,400}?)(?:\.\s|\.$|\s+copyright|$)`)
	copyrightYears = regexp.MustCompile(`(?i)(?:copyright|©)\s*©?\s*((?:(?:19|20)\d\d\s*[,–-]?\s*)+)`)
	yearPattern    = regexp.MustCompile(`(?:19|20)\d\d`)
	// A story title may follow the number.
	publishedItem = regexp.MustCompile(`^(.*?)\s*#\s*(\d{1,4})(?:\s*[-–]\s*#?\s*(\d{1,4}))?(?:\s.*)?$`)
	misreadJ      = strings.NewReplacer("/", "J", "]", "J")
	publishedList = regexp.MustCompile(`(?i)\s*(?:,|;|\band\b|&)\s*`)
)

// FindPublishedIn reads the copyright notice of a comic. A series
// counts only if its title matches exactly and all its issues appeared
// in a year the notice names, or the year after.
func (p *Provider) FindPublishedIn(ctx context.Context, text string) ([]database.CollectedIssue, error) {
	text = strings.Join(strings.Fields(text), " ")

	copyright := make(map[int]bool)
	for _, match := range copyrightYears.FindAllStringSubmatch(text, -1) {
		addYears(copyright, match[1])
	}

	var result []database.CollectedIssue
	seen := make(map[string]bool)

	// Text recognition may read the same notice twice.
	for _, notice := range publishedIn.FindAllStringSubmatch(text, -1) {
		// "(all 1999)" dates the originals of this notice.
		years := maps.Clone(copyright)
		addYears(years, notice[1])

		if len(years) == 0 {
			continue
		}

		titles, err := p.titles(ctx)
		if err != nil {
			return nil, err
		}

		title := ""

		for _, item := range publishedList.Split(notice[1], -1) {
			match := publishedItem.FindStringSubmatch(strings.TrimSpace(item))
			if match == nil {
				continue
			}

			// "BATMAN #1, #3" continues the previous title.
			if strings.TrimSpace(match[1]) != "" {
				title = match[1]
			}

			first, _ := strconv.Atoi(match[2])
			last := first
			if match[3] != "" {
				last, _ = strconv.Atoi(match[3])
			}

			if title == "" || last < first || last-first >= maxIssueRange {
				continue
			}

			issues, err := p.publishedRun(ctx, titles[publishedTitle(title)], first, last, years)
			if err != nil {
				return nil, err
			}

			// Text recognition reads the J of an italic "US-JLA" as / or ].
			if fixed := misreadJ.Replace(title); len(issues) == 0 && fixed != title {
				if issues, err = p.publishedRun(ctx, titles[publishedTitle(fixed)], first, last, years); err != nil {
					return nil, err
				}
			}

			for _, issue := range issues {
				key := issue.Comic.Series + "\x00" + strconv.Itoa(*issue.Comic.StartYear) + "\x00" + issue.Comic.Number
				if !seen[key] {
					seen[key] = true
					result = append(result, issue)
				}
			}
		}
	}

	return result, nil
}

// publishedTitle returns the title index key of a series named in a
// copyright notice. "US-Flash" names the American series.
func publishedTitle(title string) string {
	tokens := TitleTokens(title)
	if len(tokens) > 1 && tokens[0] == "us" {
		tokens = tokens[1:]
	}

	return strings.Join(tokens, " ")
}

// addYears adds the years named in text and the years after them.
func addYears(years map[int]bool, text string) {
	for _, value := range yearPattern.FindAllString(text, -1) {
		year, _ := strconv.Atoi(value)
		years[year], years[year+1] = true, true
	}
}

// publishedRun returns the issues of the only series that has all of
// them in the given years.
func (p *Provider) publishedRun(
	ctx context.Context,
	candidates []originalSeries,
	first, last int,
	years map[int]bool,
) ([]database.CollectedIssue, error) {
	var found []database.CollectedIssue

	for _, series := range candidates {
		var issues []database.CollectedIssue

		for n := first; n <= last; n++ {
			comic, _, ok, err := p.original(ctx, series.id, strconv.Itoa(n))
			if err != nil {
				return nil, err
			}

			if !ok || comic.PublicationYear == nil || !years[*comic.PublicationYear] {
				issues = nil
				break
			}

			issues = append(issues, database.CollectedIssue{Comic: comic})
		}

		if issues == nil {
			continue
		}

		if found != nil {
			return nil, nil
		}

		found = issues
	}

	return found, nil
}
