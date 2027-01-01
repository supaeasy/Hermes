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
	// it, "Originally published by DC Comics in the U.S. as JUSTICE LEAGUE
	// #6." in Panini comics, and "Reprints US-Flash #151 „Territorealis“ & #152 (all 1999)."
	// in the imprint of Dino comics.
	publishedIn = regexp.MustCompile(
		`(?i)(?:originally\s+published\s+(?:by\s+.{1,40}?\s+)?(?:in\s+the\s*u\.?\s?s[._]?\s*)?(?:in\s+)?(?:single\s+magazine\s+form\s+)?(?:in|as)|\breprints?(?:\s+(?:of|from))?)\s+(.{1,600}?)(?:\.\s|\.$|\s+copyright|$)`)
	copyrightYears = regexp.MustCompile(`(?i)(?:copyright|©)\s*©?\s*((?:(?:19|20)\d\d\s*[,–-]?\s*)+)`)
	yearPattern    = regexp.MustCompile(`(?:19|20)\d\d`)
	// A story title may follow the number.
	publishedItem = regexp.MustCompile(`^(.*?)\s*#\s*(\d{1,4}(?:\.\d{1,2})?)(?:\s*[-–]\s*#?\s*(\d{1,4}))?(?:\s.*)?$`)
	// The lines of the FSC label may stand within the notice.
	paperLabel = regexp.MustCompile(`\s*\b(?:MIX\b|(?i:paper\s+fr[ao]m|responsib\w*\s+sources)\b|FSC\S*\s+C\d{6}\b|(?i:www\.fsc\.org)\b)`)
	// Text recognition may lose the comma in "#39, NEW SUICIDE SQUAD #5".
	lostComma = regexp.MustCompile(`(#\d[\d.–-]*) ([A-Z][^#,&]*#)`)
	// "The Kingdom: Offspring „Flexibility“" and "Superboy/Risk
	// Double-Shot 1" name one-shots.
	publishedOneShot = regexp.MustCompile(`^([^„“”"»«(]+?)(?:\s+1)?\s*(?:[„“”"»«(].*)?$`)
	villainsSpecial  = regexp.MustCompile(`^new year(?:s| s)? evil (.+)$`)
	misreadJ         = strings.NewReplacer("/", "J", "]", "J")
	quotationMark    = regexp.MustCompile(`[„“”"»«]`)
	publishedList    = regexp.MustCompile(`(?i)\s*(?:,|;|\band\b|&)\s*`)
	// "Annual #1", "7" or "Suicide Squad 4-9" in the name of a collection.
	listedItem = regexp.MustCompile(`^(.*?)\s*#?\s*(\d{1,4})(?:\s*[-–]\s*#?\s*(\d{1,4}))?$`)
)

// FindPublishedIn reads the copyright notice of a comic. A series
// counts only if its title matches exactly and all its issues appeared
// in a year the notice names, or the year after. Complete reports that
// all issues of the notice were found.
func (p *Provider) FindPublishedIn(
	ctx context.Context,
	text string,
) (result []database.CollectedIssue, complete bool, err error) {
	// Text recognition reads an old-style 1 as a dotless i.
	text = strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "ı", "1")
	text = paperLabel.ReplaceAllString(text, "")

	copyright := make(map[int]bool)
	for _, match := range copyrightYears.FindAllStringSubmatch(text, -1) {
		addYears(copyright, match[1])
	}

	seen := make(map[string]bool)

	add := func(issues []database.CollectedIssue) {
		for _, issue := range issues {
			key := issue.Comic.Series + "\x00" + strconv.Itoa(*issue.Comic.StartYear) + "\x00" + issue.Comic.Number
			if !seen[key] {
				seen[key] = true
				result = append(result, issue)
			}
		}
	}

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
			return nil, false, err
		}

		title := ""
		missing := false

		for _, item := range publishedList.Split(lostComma.ReplaceAllString(notice[1], "$1, $2"), -1) {
			item = strings.TrimSpace(item)

			match := publishedItem.FindStringSubmatch(item)
			if match == nil {
				issues, err := p.publishedOneShot(ctx, titles, item, years)
				if err != nil {
					return nil, false, err
				}

				missing = missing || len(issues) == 0
				add(issues)
				continue
			}

			// "BATMAN #1, #3" continues the previous title.
			if strings.TrimSpace(match[1]) != "" {
				title = match[1]
			}

			numbers := issueNumbers(match[2], match[3])
			if title == "" || numbers == nil {
				missing = true
				continue
			}

			issues, err := p.publishedRun(ctx, titles[publishedTitle(title)], numbers, years)
			if err != nil {
				return nil, false, err
			}

			// Text recognition reads the J of an italic "US-JLA" as / or ].
			if fixed := misreadJ.Replace(title); len(issues) == 0 && fixed != title {
				if issues, err = p.publishedRun(ctx, titles[publishedTitle(fixed)], numbers, years); err != nil {
					return nil, false, err
				}
			}

			// A misspelt title such as "The Kingdo" is not in the catalog.
			if len(issues) == 0 {
				if issues, err = p.publishedRun(ctx, misspelt(titles, publishedTitle(title)), numbers, years); err != nil {
					return nil, false, err
				}
			}

			missing = missing || len(issues) == 0
			add(issues)
		}

		complete = complete || !missing
	}

	return result, complete, nil
}

// ListedIssues returns the issues that the name of a collection lists
// besides the known ones, such as "28-30 + Annual #1, JLA Heaven's
// Ladder". Other series count only if exactly one fits the years of the
// known issues. The title may be the end of a longer one: "Corps #21"
// after Green Lantern.
func (p *Provider) ListedIssues(
	ctx context.Context,
	names string,
	known []database.CollectedIssue,
) ([]database.CollectedIssue, error) {
	titles, err := p.titles(ctx)
	if err != nil {
		return nil, err
	}

	years := make(map[int]bool)
	for _, issue := range known {
		if year := issue.Comic.PublicationYear; year != nil {
			addYears(years, strconv.Itoa(*year))

			if !years[*year-1] {
				years[*year-1] = false
			}
		}
	}

	var result []database.CollectedIssue
	series, title := known[0].Comic.Series, known[0].Comic.Series

	for _, item := range strings.FieldsFunc(names, func(r rune) bool { return r == ',' || r == '+' }) {
		item = strings.TrimSpace(item)

		var issues []database.CollectedIssue

		if match := listedItem.FindStringSubmatch(item); match == nil {
			issues, err = p.publishedOneShot(ctx, titles, item, years)
		} else if numbers := issueNumbers(match[2], match[3]); numbers != nil {
			if match[1] != "" {
				title = match[1]
			}

			if title == series {
				first, _ := strconv.Atoi(numbers[0])
				issues, err = p.IssueRange(ctx, series, *known[0].Comic.StartYear, first, first+len(numbers)-1)
			} else if issues, err = p.publishedRun(ctx, titles[publishedTitle(series+" "+title)], numbers, years); err == nil && issues == nil {
				issues, err = p.publishedRun(ctx, titles[publishedTitle(title)], numbers, years)
			}
		}

		if err != nil {
			return nil, err
		}

		result = append(result, issues...)
	}

	return result, nil
}

// issueNumbers lists the numbers from first to last. Issues such as
// #23.2 stand alone.
func issueNumbers(first, last string) []string {
	if last == "" {
		return []string{first}
	}

	from, err := strconv.Atoi(first)
	to, _ := strconv.Atoi(last)

	if err != nil || to < from || to-from >= maxIssueRange {
		return nil
	}

	var numbers []string
	for n := from; n <= to; n++ {
		numbers = append(numbers, strconv.Itoa(n))
	}

	return numbers
}

// publishedTitle returns the title index key of a series named in a
// copyright notice. "US-Flash" names the American series.
func publishedTitle(title string) string {
	tokens := TitleTokens(title)
	if len(tokens) > 1 && tokens[0] == "us" {
		tokens = tokens[1:]
	}

	key := strings.Join(tokens, " ")

	// The catalog files "New Year's Evil: Gog" as "Gog (Villains)".
	if special := villainsSpecial.FindStringSubmatch(key); special != nil {
		key = special[1] + " villains"
	}

	return key
}

// publishedOneShot returns the only issue of a series that a copyright
// notice names without a number.
func (p *Provider) publishedOneShot(
	ctx context.Context,
	titles map[string][]originalSeries,
	item string,
	years map[int]bool,
) ([]database.CollectedIssue, error) {
	match := publishedOneShot.FindStringSubmatch(item)

	// An odd quotation mark means that the list was split within a
	// story title.
	if match == nil || len(quotationMark.FindAllString(item, -1))%2 != 0 {
		return nil, nil
	}

	key := publishedTitle(match[1])
	if !strings.Contains(key, " ") {
		return nil, nil
	}

	var oneShots []originalSeries
	for _, series := range titles[key] {
		if series.issues == 1 {
			oneShots = append(oneShots, series)
		}
	}

	return p.publishedRun(ctx, oneShots, []string{"1"}, years)
}

// misspelt returns the series whose title differs from an unknown one
// by a single letter, and one-shots whose title goes on: the catalog has
// "Divergence FCBD Special Edition".
func misspelt(titles map[string][]originalSeries, title string) []originalSeries {
	if len(title) < 6 || titles[title] != nil {
		return nil
	}

	var result []originalSeries
	for key, series := range titles {
		if oneLetterApart(key, title) || strings.Contains(title, " ") &&
			strings.HasPrefix(key, title+" ") && len(series) == 1 && series[0].issues == 1 {
			result = append(result, series...)
		}
	}

	return result
}

func oneLetterApart(a, b string) bool {
	if len(a) < len(b) {
		a, b = b, a
	}

	if len(a)-len(b) > 1 {
		return false
	}

	i := 0
	for i < len(b) && a[i] == b[i] {
		i++
	}

	// Digits tell series apart.
	if i == len(a) || a[i] <= '9' || i < len(b) && b[i] <= '9' {
		return false
	}

	return a[i+1:] == b[i:] || i < len(b) && a[i+1:] == b[i+1:]
}

// addYears adds the years named in text as true and the years after
// them as false.
func addYears(years map[int]bool, text string) {
	for _, value := range yearPattern.FindAllString(text, -1) {
		year, _ := strconv.Atoi(value)
		years[year] = true

		if !years[year+1] {
			years[year+1] = false
		}
	}
}

// publishedRun returns the issues of the only series that has all of
// them in the given years. A series within the named years goes before
// one that needs the year after.
func (p *Provider) publishedRun(
	ctx context.Context,
	candidates []originalSeries,
	numbers []string,
	years map[int]bool,
) ([]database.CollectedIssue, error) {
	var named, later [][]database.CollectedIssue

	for _, series := range candidates {
		if series.collected {
			continue
		}

		var issues []database.CollectedIssue
		inNamed := true

		for _, number := range numbers {
			comic, _, ok, err := p.original(ctx, series.id, number)
			if err != nil {
				return nil, err
			}

			if !ok || comic.PublicationYear == nil {
				issues = nil
				break
			}

			isNamed, allowed := years[*comic.PublicationYear]
			if !allowed {
				issues = nil
				break
			}

			inNamed = inNamed && isNamed

			issues = append(issues, database.CollectedIssue{Comic: comic})
		}

		if issues != nil && inNamed {
			named = append(named, issues)
		} else if issues != nil {
			later = append(later, issues)
		}
	}

	if len(named) == 0 {
		named = later
	}

	if len(named) != 1 {
		return nil, nil
	}

	return named[0], nil
}
