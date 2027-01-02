package database

import (
	"database/sql"
	"fmt"
	"strings"
)

// CatalogClassification stores an offline catalog identity
// independently of extracted and manually corrected metadata.
type CatalogClassification struct {
	BookID            string
	SourceModified    int64
	SourceSize        int64
	Series            string
	Number            string
	PublicationYear   int
	OriginalPublisher string
	CatalogPublisher  string
	CatalogEditionID  int64
	CatalogSnapshot   string
}

// validateCatalogClassification bounds persisted catalog
// evidence and rejects incomplete edition identities.
func validateCatalogClassification(
	input CatalogClassification,
) error {
	if input.BookID == "" ||
		len(input.BookID) > 200 ||
		input.SourceSize <= 0 ||
		strings.TrimSpace(input.Series) == "" ||
		len(input.Series) > 1000 ||
		strings.TrimSpace(input.Number) == "" ||
		len(input.Number) > 100 ||
		input.PublicationYear < 1800 ||
		input.PublicationYear > 2199 ||
		strings.TrimSpace(input.CatalogPublisher) == "" ||
		len(input.CatalogPublisher) > 1000 ||
		len(input.OriginalPublisher) > 1000 ||
		input.CatalogEditionID <= 0 ||
		strings.TrimSpace(input.CatalogSnapshot) == "" ||
		len(input.CatalogSnapshot) > 1000 {
		return fmt.Errorf("invalid catalog classification")
	}

	if strings.TrimSpace(input.OriginalPublisher) != "" &&
		normalizeComicMatchPublisher(input.OriginalPublisher) !=
			normalizeComicMatchPublisher(input.CatalogPublisher) {
		return fmt.Errorf("catalog publisher conflicts with local metadata")
	}

	return nil
}

// SaveCatalogClassification stores current catalog evidence
// and refreshes automatic universe membership atomically.
//
// Manual assignments and descriptive metadata remain untouched.
func SaveCatalogClassification(
	db *sql.DB,
	input CatalogClassification,
) error {
	if err := validateCatalogClassification(input); err != nil {
		return err
	}

	tx, err := db.Begin()

	if err != nil {
		return err
	}

	defer tx.Rollback()

	var id string

	err = tx.QueryRow(`
SELECT b.id
FROM books b
JOIN libraries l ON l.id = b.library_id
JOIN book_metadata m
    ON m.book_id = b.id
    AND m.source_modified = b.modified
    AND m.source_size = b.size
LEFT JOIN book_metadata_overrides o
    ON o.book_id = b.id
WHERE b.id = ?
  AND b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.modified = ?
  AND b.size = ?
  AND COALESCE(o.series, m.series, '') = ?
  AND COALESCE(o.number, m.number, '') = ?
  AND COALESCE(o.year, m.year) = ?
  AND COALESCE(o.publisher, m.publisher, '') = ?
  AND NOT EXISTS (
      SELECT 1
      FROM comic_universe_manual_modes mode
      WHERE mode.book_id = b.id
  )
`, input.BookID,
		input.SourceModified,
		input.SourceSize,
		input.Series,
		input.Number,
		input.PublicationYear,
		input.OriginalPublisher,
	).Scan(&id)

	if err != nil {
		return err
	}

	_, err = tx.Exec(`
INSERT INTO comic_catalog_classifications (
    book_id,
    source_modified,
    source_size,
    series,
    number,
    publication_year,
    original_publisher,
    catalog_publisher,
    catalog_edition_id,
    catalog_snapshot,
    rule_version
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(book_id) DO UPDATE SET
    source_modified = excluded.source_modified,
    source_size = excluded.source_size,
    series = excluded.series,
    number = excluded.number,
    publication_year = excluded.publication_year,
    original_publisher = excluded.original_publisher,
    catalog_publisher = excluded.catalog_publisher,
    catalog_edition_id = excluded.catalog_edition_id,
    catalog_snapshot = excluded.catalog_snapshot,
    rule_version = excluded.rule_version,
    updated_at = unixepoch()
`, input.BookID,
		input.SourceModified,
		input.SourceSize,
		input.Series,
		input.Number,
		input.PublicationYear,
		input.OriginalPublisher,
		input.CatalogPublisher,
		input.CatalogEditionID,
		input.CatalogSnapshot,
		UniverseRuleVersion,
	)

	if err != nil {
		return err
	}

	if err := refreshBookUniverse(tx, id); err != nil {
		return err
	}

	if _, err := tx.Exec(`
UPDATE chronology_matching_state
SET dirty = 1
WHERE id = 1 AND dirty = 0;

UPDATE catalog_matching_state
SET dirty = 1
WHERE id = 1 AND dirty = 0;
`); err != nil {
		return err
	}

	return tx.Commit()
}

// catalogUniverseSuggestions returns current offline
// classification evidence only when all metadata still agrees.
func catalogUniverseSuggestions(
	executor metadataExecutor,
	bookID string,
) ([]UniverseSuggestion, error) {
	var series string
	var publisher string

	err := executor.QueryRow(`
SELECT c.series, c.catalog_publisher
FROM comic_catalog_classifications c
JOIN books b ON b.id = c.book_id
JOIN libraries l ON l.id = b.library_id
JOIN book_metadata m
    ON m.book_id = b.id
    AND m.source_modified = b.modified
    AND m.source_size = b.size
LEFT JOIN book_metadata_overrides o
    ON o.book_id = b.id
WHERE c.book_id = ?
  AND b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.modified = c.source_modified
  AND b.size = c.source_size
  AND c.rule_version = ?
  AND COALESCE(o.series, m.series, '') = c.series
  AND COALESCE(o.number, m.number, '') = c.number
  AND COALESCE(o.year, m.year) = c.publication_year
  AND COALESCE(o.publisher, m.publisher, '') = c.original_publisher
`, bookID, UniverseRuleVersion).Scan(
		&series, &publisher,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	return catalogPublisherSuggestions(
		series, publisher,
	), nil
}

// catalogPublisherSuggestions preserves ordinary franchise
// precedence while labeling offline catalog provenance.
func catalogPublisherSuggestions(
	series, publisher string,
) []UniverseSuggestion {
	result := ClassifyComicUniverse(
		UniverseClassificationInput{
			Series:    series,
			Publisher: normalizeComicMatchPublisher(publisher),
		},
	)

	for index := range result {
		result[index].Evidence =
			"offline_catalog_identity"
	}

	return result
}
