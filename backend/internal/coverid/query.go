// Package coverid identifies local comics by comparing their
// first page with covers published by the Grand Comics Database.
package coverid

import (
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// query holds what an archive name says about its contents.
// It only orders candidates; the cover decides.
type query struct {
	tokens []string
	number string
	// other is the second reading of a number such as 0231: 23.1.
	other string
	// year is usually when the issue appeared, not when the series began.
	year      int
	publisher string
	language  string
}

var (
	annotationPattern = regexp.MustCompile(`\(([^()]*)\)?`)
	yearPattern       = regexp.MustCompile(`(?:^|\D)((?:19|20)\d\d)(?:\D|$)`)
	wordPattern       = regexp.MustCompile(`\p{L}+`)
	orderPattern      = regexp.MustCompile(`^\d{3}\s+`)
	volumePattern     = regexp.MustCompile(`(?i)\bvol\.?\s*\d+`)
	rangePattern      = regexp.MustCompile(`\d\s*-\s*#?\d`)
	titlePattern      = regexp.MustCompile(`^(.*?\s#?(\d{1,4}))\s+-\s+(\d{1,4})(?:\D.*)?$`)
	bracketPattern    = regexp.MustCompile(`\[([^\[\]]*)\]?`)
	releasePattern    = regexp.MustCompile(`(?i)\s+comic\s+ebook\b.*$|(?:\s+(?:digital|webrip|c2c|\S*-empire))+\s*$`)
	lastHyphen        = regexp.MustCompile(`([^\d\s])-(\d{2,3})$`)
	nextYearPattern   = regexp.MustCompile(`^\s+((?:19|20)\d\d)(?:\D|$)`)
	hashNumberPattern = regexp.MustCompile(`#\s*(\d{1,4}(?:\.\d)?)`)
	houseNamePattern  = regexp.MustCompile(`(?i)^(?:dc|marvel|image) comics\s+-\s+`)
	numberPattern     = regexp.MustCompile(`(?i)(?:\sn[or]\.?)?\s(\d{1,3}(?:\.\d)?|00?\d{3})(?:[\s,:-]|v\.?\d|$)`)
	decimalPattern    = regexp.MustCompile(`^(00?(?:\d[1-9]|[1-9]\d))([1-9])$`)
	issueRangePattern = regexp.MustCompile(`\d+\s*-\s*#?\d+`)
	volumeToken       = regexp.MustCompile(`^v0*(\d{1,3})$`)
	yearToken         = regexp.MustCompile(`^(?:19[3-9]|20[0-4])\d$`)
	pointAfter        = regexp.MustCompile(`(\D)\.`)
	pointBefore       = regexp.MustCompile(`\.(\D)`)
	ltbPattern        = regexp.MustCompile(`(?i)\bltb(\d|\b)`)
	englishPattern    = regexp.MustCompile(`(?i)digital|empire|dcp|novus|webrip|bettyboop|minutemen`)

	// Name in the archive -> part of the publisher name at GCD.
	germanPublishers = map[string]string{
		"panini": "panini", "dino": "dino", "infinity": "infinity",
		"carlsen": "carlsen", "ehapa": "ehapa", "egmont": "ehapa",
		"splitter": "splitter", "condor": "condor", "hethke": "hethke",
	}

	germanWords = map[string]bool{
		"mai": true, "okt": true, "dez": true, "januar": true, "februar": true,
		"märz": true, "juni": true, "juli": true, "oktober": true,
		"dezember": true, "sonderband": true, "teil": true,
		"das": true, "der": true, "und": true, "deutsch": true, "german": true,
	}
)

// Reasons why a comic was not identified.
const (
	reasonRange = "range"
	reasonTitle = "title"
	reasonCover = "cover"
	// Identified, but without comparing covers.
	reasonName = "name"
	// Not identified, but the intensive check may have a suggestion.
	reasonIntensive = "intensive"
	// Chosen by an administrator.
	reasonManual = database.ManualMatch
)

// cleanName returns the file name with ordinary spaces and the title
// that the catalog uses for "LTB".
func cleanName(relativePath string) string {
	stem := path.Base(strings.ReplaceAll(relativePath, "\\", "/"))
	stem = strings.TrimSuffix(stem, path.Ext(stem))

	if !strings.Contains(stem, " ") {
		if strings.Count(stem, ".") > 3 {
			stem = strings.ReplaceAll(stem, ".", " ")
		} else {
			// Keeps the point of 23.1.
			stem = pointBefore.ReplaceAllString(pointAfter.ReplaceAllString(stem, "$1 "), " $1")
		}
	}

	stem = bracketPattern.ReplaceAllString(strings.ReplaceAll(stem, "_", " "), "($1)")

	return ltbPattern.ReplaceAllString(stem, "Lustiges Taschenbuch $1")
}

// edition returns the German publisher and the language a name
// gives away, if any.
func edition(stem string) (publisher, language string) {
	for _, word := range wordPattern.FindAllString(strings.ToLower(stem), -1) {
		if name := germanPublishers[word]; name != "" && publisher == "" {
			publisher, language = name, "de"
		} else if germanWords[word] {
			language = "de"
		}
	}

	if language == "" && englishPattern.MatchString(stem) {
		language = "en"
	}

	return publisher, language
}

// parseName returns a reason when the name cannot be looked up.
// A query without a number stands for a one-shot.
func parseName(relativePath string) (query, string) {
	stem := cleanName(relativePath)

	var q query
	annotations := ""

	for _, match := range annotationPattern.FindAllStringSubmatch(stem, -1) {
		annotations += match[1] + " "
	}

	if match := yearPattern.FindStringSubmatch(annotations); match != nil {
		q.year, _ = strconv.Atoi(match[1])
	}

	q.publisher, q.language = edition(stem)

	body := annotationPattern.ReplaceAllString(stem, " ")
	body = releasePattern.ReplaceAllString(body, "")
	body = orderPattern.ReplaceAllString(strings.TrimSpace(body), "")
	body = houseNamePattern.ReplaceAllString(body, "")
	body = lastHyphen.ReplaceAllString(strings.TrimSpace(body), "$1 $2")

	// "131 - 60 Jahre Mickey" is a title after the number, not a range.
	if match := titlePattern.FindStringSubmatch(body); match != nil {
		first, _ := strconv.Atoi(match[2])
		if second, _ := strconv.Atoi(match[3]); second <= first {
			body = match[1]
		}
	}

	if rangePattern.MatchString(body) {
		return query{}, reasonRange
	}

	match := findNumber(body)
	title := body

	if match != nil {
		title = body[:match[0]]
		number := body[match[2]:match[3]]
		q.number = strings.TrimLeft(number, "0")
		if q.number == "" || q.number[0] == '.' {
			q.number = "0" + q.number
		}

		if parts := decimalPattern.FindStringSubmatch(number); parts != nil {
			q.other = strings.TrimLeft(parts[1], "0") + "." + parts[2]

			// Nobody counts to 10,000, so 00232 is 23.2.
			if len(number) == 5 {
				q.number, q.other = q.other, q.number
			}
		}

		if year := nextYearPattern.FindStringSubmatch(body[match[3]:]); year != nil && q.year == 0 {
			q.year, _ = strconv.Atoi(year[1])
		}
	}

	seen := make(map[string]bool)

	for _, token := range offline.TitleTokens(title) {
		if germanPublishers[token] == "" && !seen[token] {
			seen[token] = true
			q.tokens = append(q.tokens, token)
		}
	}

	if len(q.tokens) == 0 {
		return query{}, reasonTitle
	}

	return q, ""
}

// findNumber locates the issue number. The title may contain another one:
// in "Earth 2 003" and "Team 7 Annual 01" the number with leading zeros
// counts, in "Earth 2 10" the last of both.
func findNumber(body string) []int {
	if match := hashNumberPattern.FindStringSubmatchIndex(body); match != nil {
		return match
	}

	var found []int

	for start := 0; ; {
		match := numberPattern.FindStringSubmatchIndex(body[start:])
		if match == nil {
			return found
		}

		for i := range match {
			match[i] += start
		}

		if body[match[2]] == '0' && match[3]-match[2] > 1 {
			return match
		}

		if found == nil || strings.TrimSpace(body[found[3]:match[2]]) == "" {
			found = match
		}

		start = match[3]
	}
}

type scored struct {
	offline.CoverCandidate
	score int
	// page has the closest cover, counted from 1.
	page int
}

func issueYear(date string) int {
	if len(date) < 4 {
		return 0
	}

	year, _ := strconv.Atoi(date[:4])

	return year
}

// yearScore compares the year in the name with the one an issue appeared
// in. Only a few names have the start year of the series instead.
func (q query) yearScore(year int, startYear *int) int {
	started := startYear != nil && *startYear == q.year

	switch difference := q.year - year; {
	case year == 0 && startYear != nil && q.year < *startYear-1:
		return -10
	case year == 0 && started:
		return 3
	case year == 0:
		return 0
	case difference == 0:
		return 6
	case difference == 1 || difference == -1:
		return 3
	case started:
		return 0
	default:
		return -10
	}
}

// rank orders candidates by how well they fit the name. Series
// already found for the same title come first.
func (q query) rank(
	candidates []offline.CoverCandidate,
	known map[int64]bool,
) []scored {
	result := make([]scored, 0, len(candidates))

	for _, c := range candidates {
		score := -3*min(c.ExtraTokens, 3) - 4*c.MissingTokens

		if known[c.SeriesID] {
			score += 8
		}

		if q.publisher != "" {
			if strings.Contains(strings.ToLower(c.Publisher), q.publisher) {
				score += 6
			} else {
				score -= 6
			}
		}

		if q.year != 0 {
			score += q.yearScore(issueYear(c.Date), c.StartYear)
		}

		if c.Number != q.number && c.Number == q.other {
			score -= 2
		}

		if q.language != "" {
			if c.Language == q.language {
				score += 3
			} else {
				score -= 3
			}
		}

		result = append(result, scored{CoverCandidate: c, score: score})
	}

	sort.SliceStable(result, func(i, j int) bool {
		return result[i].score > result[j].score
	})

	return result
}
