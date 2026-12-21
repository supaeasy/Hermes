package metadata

import (
	"regexp"
	"strings"
)

// NumberKind identifies the meaning of a detected book number.
type NumberKind string

const (
	// NumberKindUnknown represents an unclassified archive.
	NumberKindUnknown NumberKind = ""

	// NumberKindIssue represents a comic issue.
	NumberKindIssue NumberKind = "issue"

	// NumberKindVolume represents a collected volume.
	NumberKindVolume NumberKind = "volume"

	// NumberKindChapter represents an individual chapter.
	NumberKindChapter NumberKind = "chapter"

	// NumberKindAnnual represents a separately numbered annual.
	NumberKindAnnual NumberKind = "annual"
)

// ParsedFilename contains descriptive information inferred
// from an archive filename before folder-based refinement.
type ParsedFilename struct {
	Title  string
	Series string
	Number string
	Kind   NumberKind
	Year   *int
}

// Compiled numbering patterns recognize explicit markers
// before attempting less certain numeric suffix detection.
var (
	volumeNumberPattern = regexp.MustCompile(
		`(?i)^(.+?)[\s_-]+(?:vol(?:ume)?\.?\s*|v\s*)([0-9]+(?:\.[0-9]+)?[a-z]?)(?:\s*[-:]\s*(.+))?$`,
	)

	chapterNumberPattern = regexp.MustCompile(
		`(?i)^(.+?)[\s_-]+(?:chapter\.?\s*|ch\.?\s*|c\s*)([0-9]+(?:\.[0-9]+)?[a-z]?)(?:\s*[-:]\s*(.+))?$`,
	)

	explicitIssuePattern = regexp.MustCompile(
		`(?i)^(.+?)[\s_-]+(?:issue\.?\s*|#\s*)(-?[0-9]+(?:\.[0-9]+)?[a-z]?)$`,
	)

	annualNumberPattern = regexp.MustCompile(
		`(?i)^(.+?)[\s_-]+annual\s*#?\s*([0-9]+[a-z]?)$`,
	)

	plainIssuePattern = regexp.MustCompile(
		`(?i)^(.+?)[\s_-]+([0-9]{2,3}(?:\.[0-9]+)?[a-z]?)$`,
	)
)

// cleanSeriesName removes surrounding separators and
// recognized release annotations from a detected series name.
func cleanSeriesName(value string) string {
	value = strings.Trim(value, " -_")

	for {
		match := parenthesisSuffixPattern.FindStringSubmatch(value)

		if len(match) != 2 || !isReleaseAnnotation(match[1]) {
			break
		}

		value = strings.TrimSuffix(value, match[0])
		value = strings.Trim(value, " -_")
	}

	return normalizeWhitespace(value)
}

// ParseFilename extracts a probable series, number,
// publication year and numbering kind from an archive name.
//
// Explicit volume, chapter and issue markers take priority.
// Ambiguous or unrecognized filenames retain their title
// without forcing an unsupported series classification.
func ParseFilename(filename string) ParsedFilename {
	title, year := cleanArchiveTitle(filename)

	result := ParsedFilename{
		Title: title,
		Year:  year,
		Kind:  NumberKindUnknown,
	}

	// The last number of a range is not an issue number.
	if collection := collectionTitle(filename); collection != "" {
		result.Title = collection
		return result
	}

	patterns := []struct {
		pattern *regexp.Regexp
		kind    NumberKind
	}{
		{annualNumberPattern, NumberKindAnnual},
		{volumeNumberPattern, NumberKindVolume},
		{chapterNumberPattern, NumberKindChapter},
		{explicitIssuePattern, NumberKindIssue},
		{plainIssuePattern, NumberKindIssue},
	}

	for _, candidate := range patterns {
		match := candidate.pattern.FindStringSubmatch(title)

		if len(match) < 3 {
			continue
		}

		series := cleanSeriesName(match[1])
		if series == "" {
			continue
		}

		result.Series = series
		result.Number = normalizeIssueNumber(match[2])
		result.Kind = candidate.kind

		// Preserve a descriptive subtitle when one is present.
		if len(match) > 3 && strings.TrimSpace(match[3]) != "" {
			result.Title = normalizeWhitespace(match[3])
		}

		return result
	}

	return result
}
