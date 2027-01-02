package offline

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// Provider exposes indexed read-only comic metadata.
type Provider struct {
	editionIndex editionTitleIndex
	originals    originalTitles
	db           *sql.DB
	details      bool
	Snapshot     string
	// Version also changes when the catalog gains new content.
	Version string

	germanEditions germanEditions
}

// Edition describes a catalog edition independently
// of local archive ownership.
type Edition struct {
	ID          int64
	SeriesID    int64
	Series      string
	Publisher   string
	Number      string
	Title       string
	Date        string
	Format      string
	ISBN        string
	VariantOfID *int64
	StartYear   *int
}

// Reprint describes a documented relationship.
// Story-level links do not establish whole-issue ownership.
type Reprint struct {
	Format             string
	StartYearUncertain bool
	OriginalVariant    bool
	ID                 int64
	OriginIssueID      int64
	Series             string
	Publisher          string
	Number             string
	StartYear          *int
	Date               string
	WholeIssue         bool
	Notes              string
}

// Open validates and opens an existing metadata snapshot.
// The library database is never attached or modified.
func Open(path string) (*Provider, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}

	info, err := os.Stat(absolute)
	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("metadata must be a regular file")
	}

	normalized := filepath.ToSlash(absolute)

	if !strings.HasPrefix(normalized, "/") {
		normalized = "/" + normalized
	}

	uri := url.URL{
		Scheme:   "file",
		Path:     normalized,
		RawQuery: "mode=ro&_pragma=query_only(1)",
	}

	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	var schemaVersion, snapshot, source, revision string
	var details bool

	err = db.QueryRow(`
SELECT
    MAX(CASE WHEN key = 'schema_version' THEN value END),
    MAX(CASE WHEN key = 'snapshot_date' THEN value END),
    MAX(CASE WHEN key = 'source' THEN value END),
    COALESCE(MAX(CASE WHEN key = 'revision' THEN value END), '1'),
    EXISTS (SELECT 1 FROM sqlite_master WHERE name = 'issue_details')
FROM metadata_info
`).Scan(&schemaVersion, &snapshot, &source, &revision, &details)

	if err != nil {
		db.Close()
		return nil, fmt.Errorf("metadata validation: %w", err)
	}

	if schemaVersion != "1" ||
		snapshot == "" ||
		source != "Grand Comics Database" {
		db.Close()
		return nil, fmt.Errorf("unsupported metadata snapshot")
	}

	return &Provider{
		db:       db,
		details:  details,
		Snapshot: snapshot,
		Version:  snapshot + "." + revision,
	}, nil
}

// Close releases the independent metadata connection.
func (p *Provider) Close() error {
	return p.db.Close()
}

// FindEditions retrieves bounded exact-title candidates.
// It does not silently select a printing or variant.
func (p *Provider) FindEditions(
	ctx context.Context,
	series string,
	limit int,
) ([]Edition, error) {
	series = strings.TrimSpace(series)

	if series == "" || len(series) > 1000 {
		return nil, fmt.Errorf("invalid series name")
	}

	if limit < 1 || limit > 200 {
		return nil, fmt.Errorf("invalid edition limit")
	}

	rows, err := p.db.QueryContext(ctx, `
SELECT
    i.id,
    s.id,
    s.name,
    COALESCE(pub.name, ''),
    COALESCE(i.number, ''),
    COALESCE(i.title, ''),
    COALESCE(i.key_date, ''),
    COALESCE(s.publishing_format, ''),
    COALESCE(i.valid_isbn, ''),
    i.variant_of_id,
    s.year_began
FROM series s
JOIN issues i ON i.series_id = s.id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE s.name = ? COLLATE NOCASE
ORDER BY
    s.year_began,
    s.id,
    i.sort_code,
    i.id
LIMIT ?
`, series, limit)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]Edition, 0)

	for rows.Next() {
		var item Edition

		if err := rows.Scan(
			&item.ID,
			&item.SeriesID,
			&item.Series,
			&item.Publisher,
			&item.Number,
			&item.Title,
			&item.Date,
			&item.Format,
			&item.ISBN,
			&item.VariantOfID,
			&item.StartYear,
		); err != nil {
			return nil, err
		}

		result = append(result, item)
	}

	return result, rows.Err()
}

// ListReprints retrieves original issue identities
// referenced by the selected catalog edition.
//
// Explicit issue-to-issue links are distinguished
// from partial story-level reprints.
func (p *Provider) ListReprints(
	ctx context.Context,
	editionID int64,
) ([]Reprint, error) {
	if editionID <= 0 {
		return nil, fmt.Errorf("invalid edition ID")
	}

	rows, err := p.db.QueryContext(ctx, `
WITH links AS (
    SELECT
        r.id,
        r.origin_issue_id AS original_issue,
        CASE
            WHEN r.origin_id IS NULL
             AND r.target_id IS NULL
             AND TRIM(COALESCE(r.notes, '')) = ''
            THEN 1 ELSE 0
        END AS whole_issue,
        COALESCE(r.notes, '') AS notes
    FROM reprints r
    WHERE r.target_issue_id = ?
      AND r.origin_issue_id IS NOT NULL

    UNION

    SELECT
        r.id,
        COALESCE(r.origin_issue_id, origin.issue_id),
        0,
        COALESCE(r.notes, '')
    FROM stories target
    JOIN reprints r ON r.target_id = target.id
    LEFT JOIN stories origin ON origin.id = r.origin_id
    WHERE target.issue_id = ?
)
SELECT
    links.id,
    i.id,
    s.name,
    COALESCE(pub.name, ''),
    COALESCE(i.number, ''),
    s.year_began,
    COALESCE(i.key_date, ''),
    COALESCE(s.publishing_format, ''),
    COALESCE(s.year_began_uncertain, 0),
    i.variant_of_id IS NOT NULL,
    links.whole_issue,
    links.notes
FROM links
JOIN issues i ON i.id = links.original_issue
JOIN series s ON s.id = i.series_id
LEFT JOIN publishers pub ON pub.id = s.publisher_id
WHERE i.id != ?
ORDER BY links.id, links.whole_issue DESC, i.id
LIMIT 10001
`, editionID, editionID, editionID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	result := make([]Reprint, 0)

	for rows.Next() {
		var item Reprint

		if err := rows.Scan(
			&item.ID,
			&item.OriginIssueID,
			&item.Series,
			&item.Publisher,
			&item.Number,
			&item.StartYear,
			&item.Date,
			&item.Format,
			&item.StartYearUncertain,
			&item.OriginalVariant,
			&item.WholeIssue,
			&item.Notes,
		); err != nil {
			return nil, err
		}

		result = append(result, item)

		if len(result) > 10000 {
			return nil, fmt.Errorf("reprint limit exceeded")
		}
	}

	return result, rows.Err()
}
