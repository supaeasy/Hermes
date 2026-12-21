package offline

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"hermes/internal/database"
)

const (
	maxDetailNames   = 2000
	maxDetailSummary = 10000
)

// HasDetails reports whether the catalog knows credits,
// characters and summaries. Older catalogs do not.
func (p *Provider) HasDetails() bool {
	return p.details
}

// Details describes a catalog issue. What it does not say itself is
// taken from the original issues it contains, because translations
// are often listed without credits. IssueID may be zero.
func (p *Provider) Details(
	ctx context.Context,
	issueID int64,
	originals []database.ComicReference,
) (database.BookMetadata, error) {
	result, err := p.issueDetails(ctx, issueID)
	if err != nil {
		return result, err
	}

	var titles, summaries []string
	sources := make([]database.BookMetadata, 0, len(originals))

	for _, original := range originals {
		id, err := p.findIssue(ctx, original)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}

		if err != nil {
			return result, err
		}

		source, err := p.issueDetails(ctx, id)
		if err != nil {
			return result, err
		}

		sources = append(sources, source)

		if source.Title != "" {
			titles = append(titles, source.Title)
		}

		if source.Summary != "" {
			summary := source.Summary
			if len(originals) > 1 {
				summary = original.Series + " #" + original.Number + ": " + summary
			}
			summaries = append(summaries, summary)
		}
	}

	if result.Title == "" {
		result.Title = shorten(strings.Join(titles, " / "), " / ", 500)
	}

	if result.Summary == "" {
		result.Summary = strings.Join(summaries, "\n\n")
	}

	result.Summary = shorten(result.Summary, " ", maxDetailSummary)

	for _, field := range []func(*database.BookMetadata) *string{
		func(m *database.BookMetadata) *string { return &m.Writer },
		func(m *database.BookMetadata) *string { return &m.Penciller },
		func(m *database.BookMetadata) *string { return &m.Inker },
		func(m *database.BookMetadata) *string { return &m.Colorist },
		func(m *database.BookMetadata) *string { return &m.Letterer },
		func(m *database.BookMetadata) *string { return &m.CoverArtist },
		func(m *database.BookMetadata) *string { return &m.Editor },
		func(m *database.BookMetadata) *string { return &m.Genre },
		func(m *database.BookMetadata) *string { return &m.Characters },
		func(m *database.BookMetadata) *string { return &m.Teams },
		func(m *database.BookMetadata) *string { return &m.StoryArc },
		func(m *database.BookMetadata) *string { return &m.AgeRating },
	} {
		value := field(&result)

		if *value == "" {
			*value = mergeNames(sources, field)
		}

		*value = shorten(*value, ", ", maxDetailNames)
	}

	return result, nil
}

func mergeNames(
	sources []database.BookMetadata,
	field func(*database.BookMetadata) *string,
) string {
	seen := make(map[string]bool)
	var names []string

	for i := range sources {
		for name := range strings.SplitSeq(*field(&sources[i]), ", ") {
			if name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}

	return strings.Join(names, ", ")
}

// shorten cuts text at the last separator that fits.
func shorten(text, separator string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}

	text = string([]rune(text)[:limit])

	if end := strings.LastIndex(text, separator); end > 0 {
		text = text[:end]
	}

	return text
}

// issueDetails returns empty fields for unknown issues.
func (p *Provider) issueDetails(ctx context.Context, issueID int64) (database.BookMetadata, error) {
	var m database.BookMetadata

	if issueID == 0 || !p.details {
		return m, nil
	}

	var date string

	err := p.db.QueryRowContext(ctx, `
SELECT i.key_date, COALESCE(NULLIF(d.title, ''), i.title), COALESCE(d.imprint, ''),
    COALESCE(d.writer, ''), COALESCE(d.penciller, ''), COALESCE(d.inker, ''),
    COALESCE(d.colorist, ''), COALESCE(d.letterer, ''), COALESCE(d.cover_artist, ''),
    COALESCE(d.editor, ''), COALESCE(d.genre, ''), COALESCE(d.characters, ''),
    COALESCE(d.teams, ''), COALESCE(d.story_arc, ''), COALESCE(d.summary, ''),
    COALESCE(d.age_rating, '')
FROM issues i LEFT JOIN issue_details d ON d.issue_id = i.id
WHERE i.id = ?
`, issueID).Scan(
		&date, &m.Title, &m.Imprint,
		&m.Writer, &m.Penciller, &m.Inker,
		&m.Colorist, &m.Letterer, &m.CoverArtist,
		&m.Editor, &m.Genre, &m.Characters,
		&m.Teams, &m.StoryArc, &m.Summary,
		&m.AgeRating,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return m, nil
	}

	if err != nil {
		return m, err
	}

	// Unknown parts of a date are zero, such as 1998-05-00.
	for i, part := range strings.SplitN(date, "-", 3) {
		if value, err := strconv.Atoi(part); err == nil && value > 0 {
			*[]**int{&m.Year, &m.Month, &m.Day}[i] = &value
		}
	}

	m.WebReference = fmt.Sprintf("https://www.comics.org/issue/%d/", issueID)

	return m, nil
}

// findIssue looks up a linked original issue in the catalog.
func (p *Provider) findIssue(ctx context.Context, comic database.ComicReference) (int64, error) {
	var id int64

	err := p.db.QueryRowContext(ctx, `
SELECT i.id
FROM series s
JOIN issues i ON i.series_id = s.id
LEFT JOIN publishers p ON p.id = s.publisher_id
WHERE s.name = ? COLLATE NOCASE AND i.number = ? AND i.variant_of_id IS NULL
  AND (? IS NULL OR s.year_began = ?)
ORDER BY COALESCE(p.name, '') = ? DESC,
    EXISTS (SELECT 1 FROM issue_details d WHERE d.issue_id = i.id) DESC, i.id
LIMIT 1
`, comic.Series, comic.Number, comic.StartYear, comic.StartYear, comic.Publisher).Scan(&id)

	return id, err
}
