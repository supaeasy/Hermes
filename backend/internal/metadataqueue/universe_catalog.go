package metadataqueue

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"

	"hermes/internal/activity"
	"hermes/internal/database"
	"hermes/internal/offline"
)

const (
	catalogClassificationInterval = 2 * time.Second
	catalogClassificationRetry    = time.Minute
	catalogClassificationBudget   = 250 * time.Millisecond
	catalogClassificationBatch    = 8
)

// nextCatalogClassification retrieves one unclassified
// comic with sufficient current metadata for catalog lookup.
//
// Manual assignments, manga, previously inspected identities
// and existing collected editions are excluded.
func nextCatalogClassification(
	ctx context.Context,
	db *sql.DB,
	snapshot, cursor string,
) (database.CatalogClassification, error) {
	var result database.CatalogClassification

	result.CatalogSnapshot = snapshot

	err := db.QueryRowContext(ctx, `
SELECT
    b.id,
    b.modified,
    b.size,
    COALESCE(o.series, m.series, ''),
    COALESCE(o.number, m.number, ''),
    COALESCE(o.year, m.year),
    COALESCE(o.publisher, m.publisher, '')
FROM books b

JOIN libraries l
    ON l.id = b.library_id

JOIN book_metadata m
    ON m.book_id = b.id
    AND m.source_modified = b.modified
    AND m.source_size = b.size

LEFT JOIN book_metadata_overrides o
    ON o.book_id = b.id

WHERE b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.id > ?
  AND b.size > 0

  AND length(trim(COALESCE(o.series, m.series, '')))
      BETWEEN 1 AND 1000

  AND length(trim(COALESCE(o.number, m.number, '')))
      BETWEEN 1 AND 100

  AND COALESCE(o.year, m.year)
      BETWEEN 1800 AND 2199

  AND trim(COALESCE(o.publisher, m.publisher, '')) = ''

  AND instr(
      lower(COALESCE(o.series, m.series, '')),
      'omnibus'
  ) = 0

  AND NOT EXISTS (
      SELECT 1
      FROM comic_universe_manual_modes mode
      WHERE mode.book_id = b.id
  )

  AND NOT EXISTS (
      SELECT 1
      FROM comic_universe_memberships um
      WHERE um.book_id = b.id
        AND (
            um.source = 'manual'
            OR (
                um.source = 'automatic'
                AND um.source_modified = b.modified
                AND um.source_size = b.size
                AND um.rule_version = ?
            )
        )
  )

  AND NOT EXISTS (
      SELECT 1
      FROM collected_editions ce
      WHERE ce.book_id = b.id
        AND ce.source_modified = b.modified
        AND ce.source_size = b.size
  )

  AND NOT EXISTS (
      SELECT 1
      FROM comic_catalog_classification_attempts a
      WHERE a.book_id = b.id
        AND a.source_modified = b.modified
        AND a.source_size = b.size
        AND a.series = COALESCE(o.series, m.series, '')
        AND a.number = COALESCE(o.number, m.number, '')
        AND a.publication_year = COALESCE(o.year, m.year)
        AND a.original_publisher =
            COALESCE(o.publisher, m.publisher, '')
        AND a.catalog_snapshot = ?
        AND a.rule_version = ?
  )

ORDER BY b.id
LIMIT 1
`, cursor,
		database.UniverseRuleVersion,
		snapshot,
		database.UniverseRuleVersion,
	).Scan(
		&result.BookID,
		&result.SourceModified,
		&result.SourceSize,
		&result.Series,
		&result.Number,
		&result.PublicationYear,
		&result.OriginalPublisher,
	)

	return result, err
}

// recordCatalogClassificationAttempt remembers a completed
// lookup for the exact metadata and catalog snapshot.
//
// Transient lookup failures are not recorded as completed.
func recordCatalogClassificationAttempt(
	ctx context.Context,
	db *sql.DB,
	input database.CatalogClassification,
	status string,
) error {
	_, err := db.ExecContext(ctx, `
INSERT INTO comic_catalog_classification_attempts (
    book_id,
    source_modified,
    source_size,
    series,
    number,
    publication_year,
    original_publisher,
    catalog_snapshot,
    rule_version,
    status
)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)

ON CONFLICT(book_id) DO UPDATE SET
    source_modified = excluded.source_modified,
    source_size = excluded.source_size,
    series = excluded.series,
    number = excluded.number,
    publication_year = excluded.publication_year,
    original_publisher = excluded.original_publisher,
    catalog_snapshot = excluded.catalog_snapshot,
    rule_version = excluded.rule_version,
    status = excluded.status,
    checked_at = unixepoch()
`, input.BookID,
		input.SourceModified,
		input.SourceSize,
		input.Series,
		input.Number,
		input.PublicationYear,
		input.OriginalPublisher,
		input.CatalogSnapshot,
		database.UniverseRuleVersion,
		status,
	)

	return err
}

// classifyOfflineUniverses resolves unclassified standalone
// comics in small reader-aware background batches.
//
// Catalog access remains read-only. Successful classifications
// are stored separately from original comic metadata.
func (w *Worker) classifyOfflineUniverses(
	ctx context.Context,
) {
	if w.offlineProvider == nil ||
		ctx.Err() != nil ||
		activity.Reader.Busy() ||
		time.Now().Before(w.catalogClassifyNext) {
		return
	}

	if !activity.Background.TryBeginMetadata() {
		return
	}

	defer activity.Background.EndMetadata()

	w.catalogClassifyNext = time.Now().Add(
		catalogClassificationInterval,
	)

	started := time.Now()
	checked := 0
	matched := 0

	for checked < catalogClassificationBatch {
		if ctx.Err() != nil ||
			activity.Reader.Busy() ||
			time.Since(started) >= catalogClassificationBudget {
			break
		}

		input, err := nextCatalogClassification(
			ctx,
			w.db,
			w.offlineProvider.Snapshot,
			w.catalogClassifyCursor,
		)

		if errors.Is(err, sql.ErrNoRows) {
			w.catalogClassifyCursor = ""
			w.catalogClassifyNext = time.Now().Add(
				catalogClassificationRetry,
			)
			break
		}

		if err != nil {
			if ctx.Err() == nil {
				log.Printf(
					"Catalog classification discovery: %v",
					err,
				)
			}

			w.catalogClassifyNext = time.Now().Add(
				catalogClassificationRetry,
			)
			break
		}

		if activity.Reader.Busy() {
			break
		}

		w.catalogClassifyCursor = input.BookID

		lookupCtx, cancel := context.WithTimeout(
			ctx, 2*time.Second,
		)

		identity, err := w.offlineProvider.ResolveCatalogUniverse(
			lookupCtx,
			offline.EditionRequest{
				Series:    input.Series,
				Number:    input.Number,
				Publisher: input.OriginalPublisher,
				Year:      &input.PublicationYear,
			},
		)

		cancel()
		checked++

		if err != nil {
			if ctx.Err() == nil {
				log.Printf(
					"Catalog classification lookup %s: %v",
					input.BookID, err,
				)
			}

			continue
		}

		if ctx.Err() != nil ||
			activity.Reader.Busy() {
			break
		}

		if identity.Status == "matched" {
			input.CatalogPublisher = identity.Publisher
			input.CatalogEditionID = identity.EditionID

			err := database.SaveCatalogClassification(
				w.db, input,
			)

			if err != nil {
				if !errors.Is(err, sql.ErrNoRows) {
					log.Printf(
						"Catalog classification save %s: %v",
						input.BookID, err,
					)
				}

				continue
			}

			matched++
		}

		if err := recordCatalogClassificationAttempt(
			ctx, w.db, input, identity.Status,
		); err != nil {
			if ctx.Err() == nil {
				log.Printf(
					"Catalog classification attempt %s: %v",
					input.BookID, err,
				)
			}
		}
	}

	if checked > 0 {
		log.Printf(
			"Offline classification: %d checked, %d matched, %s",
			checked, matched, time.Since(started),
		)
	}
}
