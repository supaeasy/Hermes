package database

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// ComicReference describes a comic independently of
// its local filename or archive identity.
type ComicReference struct {
	Series          string `json:"series"`
	Number          string `json:"number"`
	NumberKind      string `json:"numberKind"`
	Publisher       string `json:"publisher"`
	StartYear       *int   `json:"startYear"`
	RunVolume       *int   `json:"runVolume"`
	PublicationYear *int   `json:"publicationYear"`
}

// ComicMatchCandidate describes a possible local match.
type ComicMatchCandidate struct {
	BookID          string `json:"bookId"`
	SeriesID        string `json:"seriesId"`
	Title           string `json:"title"`
	Series          string `json:"series"`
	Number          string `json:"number"`
	NumberKind      string `json:"numberKind"`
	Publisher       string `json:"publisher"`
	StartYear       *int   `json:"startYear"`
	RunVolume       *int   `json:"runVolume"`
	PublicationYear *int   `json:"publicationYear"`

	// HasOriginals is true for a comic with linked original issues.
	HasOriginals bool `json:"-"`
}

// ComicMatchResult distinguishes confident matches from
// ambiguous or insufficiently identified local candidates.
type ComicMatchResult struct {
	Status     string                `json:"status"`
	BookID     string                `json:"bookId"`
	Candidates []ComicMatchCandidate `json:"candidates"`
}

var comicIssuePattern = regexp.MustCompile(
	`^(-?)([0-9]+)(.*)$`,
)

// normalizeComicMatchText performs conservative text
// normalization while preserving meaningful punctuation.
func normalizeComicMatchText(value string) string {
	value = strings.NewReplacer(
		"\u2018", "'",
		"\u2019", "'",
		"\u2013", "-",
		"\u2014", "-",
	).Replace(value)

	value = strings.Join(strings.Fields(value), " ")

	// Sources write "Superman/Batman" and "Superman / Batman".
	value = strings.NewReplacer(" / ", "/", " /", "/", "/ ", "/").Replace(value)

	return strings.ToLower(value)
}

// seriesSeparator is what sources put between the parts of a series name.
var seriesSeparator = regexp.MustCompile(`(?:[:,]| [-:,])+ `)

// normalizeComicSeries compares series names the way all sources write
// them, such as "Spawn: Godslayer" and "Spawn Godslayer".
func normalizeComicSeries(value string) string {
	value = seriesSeparator.ReplaceAllString(normalizeComicMatchText(value), " ")

	// The timeline names these differently than the catalog.
	switch value {
	case "sinestro corps special":
		return "green lantern sinestro corps special"
	case "tales of the sinestro corps superman-prime":
		return "tales of the sinestro corps superman prime"
	default:
		return value
	}
}

// migrateMatchKeys brings stored match keys in line with
// normalizeComicSeries.
func migrateMatchKeys(db *sql.DB) error {
	for _, table := range []string{"catalog_comics", "collected_edition_issues"} {
		changed := make(map[string]string)

		if err := eachRow(db, `SELECT DISTINCT match_key FROM `+table,
			func(scan func(...any) error) error {
				var key string
				if err := scan(&key); err != nil {
					return err
				}

				series, number, _ := strings.Cut(key, "\x00")
				if current := normalizeComicSeries(series) + "\x00" + number; current != key {
					changed[key] = current
				}

				return nil
			}); err != nil {
			return err
		}

		tx, err := db.Begin()
		if err != nil {
			return err
		}

		for key, current := range changed {
			if _, err := tx.Exec(`UPDATE `+table+` SET match_key = ? WHERE match_key = ?`, current, key); err != nil {
				tx.Rollback()
				return err
			}
		}

		if err := tx.Commit(); err != nil {
			return err
		}
	}

	return nil
}

// normalizeComicMatchPublisher handles known publisher aliases.
func normalizeComicMatchPublisher(value string) string {
	value = normalizeComicMatchText(value)

	switch value {
	case "marvel comics", "marvel entertainment",
		"marvel entertainment, inc.", "marvel entertainment, llc":
		return "marvel"
	case "dc comics", "dc entertainment":
		return "dc"
	default:
		return value
	}
}

// normalizeComicMatchNumber removes insignificant leading
// zeroes without discarding decimals, signs or suffixes.
func normalizeComicMatchNumber(value string) string {
	value = normalizeComicMatchText(value)
	value = strings.TrimSpace(
		strings.TrimPrefix(value, "#"),
	)

	parts := comicIssuePattern.FindStringSubmatch(value)

	if len(parts) != 4 {
		return value
	}

	digits := strings.TrimLeft(parts[2], "0")

	if digits == "" {
		digits = "0"
	}

	return parts[1] + digits + parts[3]
}

// compatibleComicNumber checks an optional numeric
// identifier without treating unknown values as conflicts.
func compatibleComicNumber(expected, actual *int) bool {
	return expected == nil ||
		actual == nil ||
		*expected == *actual
}

// exactComicNumber reports whether both numeric
// identifiers are known and identical.
func exactComicNumber(expected, actual *int) bool {
	return expected != nil &&
		actual != nil &&
		*expected == *actual
}

// MatchComicCandidates conservatively resolves a comic
// reference against available local candidate metadata.
//
// Series, start year and number already name a single issue. Its
// publication year only counts while the start year is unknown, because
// sources date the same issue by its cover or by its day of sale.
func MatchComicCandidates(
	reference ComicReference,
	candidates []ComicMatchCandidate,
) ComicMatchResult {
	result := ComicMatchResult{
		Status:     "missing",
		Candidates: make([]ComicMatchCandidate, 0),
	}

	series := normalizeComicSeries(reference.Series)
	number := normalizeComicMatchNumber(reference.Number)
	publisher := normalizeComicMatchPublisher(reference.Publisher)

	if series == "" || number == "" {
		result.Status = "uncertain"
		return result
	}

	seen := make(map[string]bool)

	for _, candidate := range candidates {
		if candidate.BookID == "" || seen[candidate.BookID] {
			continue
		}

		if normalizeComicSeries(candidate.Series) != series ||
			normalizeComicMatchNumber(candidate.Number) != number {
			continue
		}

		candidatePublisher := normalizeComicMatchPublisher(
			candidate.Publisher,
		)

		if publisher != "" &&
			candidatePublisher != "" &&
			publisher != candidatePublisher {
			continue
		}

		if reference.NumberKind != "" &&
			reference.NumberKind != "unknown" &&
			candidate.NumberKind != "" &&
			candidate.NumberKind != "unknown" &&
			reference.NumberKind != candidate.NumberKind {
			continue
		}

		sameRun := exactComicNumber(
			reference.StartYear, candidate.StartYear,
		)

		if !compatibleComicNumber(
			reference.StartYear, candidate.StartYear,
		) || !compatibleComicNumber(
			reference.RunVolume, candidate.RunVolume,
		) || !sameRun && !compatibleComicNumber(
			reference.PublicationYear, candidate.PublicationYear,
		) {
			continue
		}

		seen[candidate.BookID] = true

		result.Candidates = append(
			result.Candidates, candidate,
		)
	}

	if len(result.Candidates) == 0 {
		return result
	}

	if len(result.Candidates) > 1 {
		result.Status = "ambiguous"
		return result
	}

	candidate := result.Candidates[0]

	result.Status = "uncertain"

	// Require a matching run identifier rather than
	// assuming that one local candidate is necessarily correct.
	runConfirmed := exactComicNumber(
		reference.StartYear, candidate.StartYear,
	) || exactComicNumber(
		reference.RunVolume, candidate.RunVolume,
	)

	if !runConfirmed {
		return result
	}

	// Unknown values cannot establish requested identifiers.
	if reference.StartYear != nil &&
		!exactComicNumber(reference.StartYear, candidate.StartYear) {
		return result
	}

	if reference.RunVolume != nil &&
		!exactComicNumber(reference.RunVolume, candidate.RunVolume) {
		return result
	}

	if reference.PublicationYear != nil &&
		!exactComicNumber(reference.StartYear, candidate.StartYear) &&
		!exactComicNumber(
			reference.PublicationYear,
			candidate.PublicationYear,
		) {
		return result
	}

	if publisher != "" &&
		publisher != normalizeComicMatchPublisher(candidate.Publisher) {
		return result
	}

	if reference.NumberKind == "" ||
		reference.NumberKind == "unknown" ||
		reference.NumberKind != candidate.NumberKind {
		return result
	}

	result.Status = "matched"
	result.BookID = candidate.BookID

	return result
}

// LoadComicMatchCandidates loads current local comic
// identities without opening any source archives.
//
// The returned snapshot can be reused when resolving
// multiple entries in the same imported reading list.
func LoadComicMatchCandidates(
	db *sql.DB,
) ([]ComicMatchCandidate, error) {
	return loadComicMatchCandidates(db)
}

// comicCandidateQuerier supports consistent candidate snapshots
// through either a database connection or an existing transaction.
type comicCandidateQuerier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// loadComicMatchCandidates retrieves current comic identities
// using the supplied database query executor.
func loadComicMatchCandidates(
	executor comicCandidateQuerier,
) ([]ComicMatchCandidate, error) {
	rows, err := executor.Query(`
SELECT
    b.id,
    s.id,
    ` + bookDisplayTitle("b") + `,
    COALESCE(o.series, m.series),
    COALESCE(o.number, m.number),
    COALESCE(o.number_kind, c.number_kind),
    COALESCE(
        o.publisher,
        NULLIF(m.publisher, ''),
        NULLIF(si.publisher, ''),
        NULLIF(s.publisher, ''),
        cc.catalog_publisher,
        ''
    ),
    COALESCE(si.start_year, s.start_year),
    COALESCE(si.run_volume, s.run_volume),
    COALESCE(o.year, m.year),
    EXISTS (
        SELECT 1
        FROM collected_editions ce
        JOIN collected_edition_issues ci ON ci.book_id = ce.book_id
        WHERE ce.book_id = b.id
          AND ce.source_modified = b.modified
          AND ce.source_size = b.size
    )
` + strings.Replace(
		currentSeriesMembership,
		"WHERE b.available = 1",
		`LEFT JOIN series_identity_overrides si
            ON si.series_id = s.id
            AND EXISTS (
                SELECT 1
                FROM series_identity_members sim
                WHERE sim.series_id = s.id
                  AND sim.book_id = b.id
                  AND sim.source_modified = b.modified
                  AND sim.source_size = b.size
            )
         LEFT JOIN comic_catalog_classifications cc
            ON cc.book_id = b.id
            AND cc.source_modified = b.modified
            AND cc.source_size = b.size
            AND cc.series = COALESCE(o.series, m.series, '')
            AND cc.number = COALESCE(o.number, m.number, '')
            AND cc.publication_year = COALESCE(o.year, m.year)
            AND cc.original_publisher = COALESCE(o.publisher, m.publisher, '')
            AND cc.rule_version = `+fmt.Sprint(UniverseRuleVersion)+`
            AND o.publisher IS NULL
         WHERE b.available = 1 AND EXISTS (
    SELECT 1 FROM libraries l
    WHERE l.id = b.library_id
      AND l.type IN ('comics', 'mixed')
) AND b.id NOT IN `+hiddenVersions(anyProgress),
		1,
	) + `
ORDER BY b.id
`)

	if err != nil {
		return nil, fmt.Errorf("load comic candidates: %w", err)
	}

	defer rows.Close()

	candidates := make([]ComicMatchCandidate, 0)

	for rows.Next() {
		var candidate ComicMatchCandidate

		if err := rows.Scan(
			&candidate.BookID,
			&candidate.SeriesID,
			&candidate.Title,
			&candidate.Series,
			&candidate.Number,
			&candidate.NumberKind,
			&candidate.Publisher,
			&candidate.StartYear,
			&candidate.RunVolume,
			&candidate.PublicationYear,
			&candidate.HasOriginals,
		); err != nil {
			return nil, err
		}

		candidates = append(candidates, candidate)
	}

	return candidates, rows.Err()
}
