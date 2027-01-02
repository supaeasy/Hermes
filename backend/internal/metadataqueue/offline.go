package metadataqueue

import (
	"context"
	"errors"
	"log"
	"time"

	"hermes/internal/activity"
	"hermes/internal/database"
	"hermes/internal/offline"
)

const (
	offlineBatchSize     = 64
	offlineRetryInterval = 5 * time.Minute
	offlineBatchBudget   = 250 * time.Millisecond
)

// SetOfflineProvider configures optional local catalog
// enrichment before the metadata worker starts.
func (w *Worker) SetOfflineProvider(
	provider *offline.Provider,
) {
	w.offlineProvider = provider
}

// enrichOffline processes bounded batches of collected
// editions while respecting interactive reader activity.
//
// The catalog database remains read-only. Existing
// collected-edition records are never replaced.
func (w *Worker) enrichOffline(ctx context.Context) {
	w.detectCollectedLocations(ctx)
	w.classifyOfflineUniverses(ctx)
	if w.offlineProvider == nil ||
		ctx.Err() != nil ||
		time.Now().Before(w.offlineNext) ||
		activity.Reader.Busy() {
		return
	}

	if !activity.Background.TryBeginMetadata() {
		return
	}

	defer activity.Background.EndMetadata()

	if activity.Reader.Busy() {
		return
	}

	started := time.Now()

	rows, err := w.db.QueryContext(ctx, `
SELECT b.id
FROM books b

JOIN book_metadata m
    ON m.book_id = b.id

LEFT JOIN collected_editions ce
    ON ce.book_id = b.id

WHERE b.available = 1 AND EXISTS (
    SELECT 1 FROM libraries l
    WHERE l.id = b.library_id
      AND l.type IN ('comics', 'mixed')
)
  AND b.modified = m.source_modified
  AND b.size = m.source_size
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND instr(lower(m.series), 'omnibus') > 0
  AND ce.book_id IS NULL
  AND b.id > ?

ORDER BY b.id
LIMIT ?
`, w.offlineCursor, offlineBatchSize)

	if err != nil {
		log.Printf("Offline enrichment discovery: %v", err)

		w.offlineNext = time.Now().Add(
			offlineRetryInterval,
		)

		return
	}

	ids := make([]string, 0, offlineBatchSize)

	for rows.Next() {
		var id string

		if err := rows.Scan(&id); err != nil {
			rows.Close()

			log.Printf("Offline enrichment scan: %v", err)

			w.offlineNext = time.Now().Add(
				offlineRetryInterval,
			)

			return
		}

		ids = append(ids, id)
	}

	scanErr := rows.Err()
	closeErr := rows.Close()

	if scanErr != nil || closeErr != nil {
		log.Printf(
			"Offline enrichment discovery incomplete: %v / %v",
			scanErr, closeErr,
		)

		w.offlineNext = time.Now().Add(
			offlineRetryInterval,
		)

		return
	}

	checked := 0
	saved := 0
	issues := 0

	for _, id := range ids {
		if ctx.Err() != nil ||
			activity.Reader.Busy() ||
			time.Since(started) >= offlineBatchBudget {
			break
		}

		result, err := w.offlineProvider.EnrichCollectedEdition(
			ctx, w.db, id, true,
		)

		if err != nil {
			if ctx.Err() != nil {
				break
			}

			if !errors.Is(
				err, database.ErrCollectedEditionExists,
			) {
				log.Printf(
					"Offline enrichment %s: %v",
					id, err,
				)
			}
		} else if result.Status == "saved" {
			saved++
			issues += result.WholeIssues
		}

		w.offlineCursor = id
		checked++
	}

	if saved > 0 {
		log.Printf(
			"Offline enrichment: %d collections, %d issue associations, %s",
			saved, issues, time.Since(started),
		)
	}

	// Completed passes wait before checking for new
	// books or retrying previously unresolved identities.
	if checked == len(ids) &&
		len(ids) < offlineBatchSize {
		w.offlineCursor = ""

		w.offlineNext = time.Now().Add(
			offlineRetryInterval,
		)
	}
}
