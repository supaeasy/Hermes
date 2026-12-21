// Package metadataqueue manages persistent background
// metadata extraction and automatic series assignment.
package metadataqueue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"time"

	"hermes/internal/activity"
	"hermes/internal/catalog"
	"hermes/internal/database"
	"hermes/internal/lore"
	"hermes/internal/metadata"
	"hermes/internal/offline"
)

// PollInterval controls how frequently idle metadata
// workers check for pending extraction jobs.
const PollInterval = 2 * time.Second

// ScheduleInterval controls how frequently newly scanned
// archives are discovered for metadata extraction.
const ScheduleInterval = 15 * time.Second

// Worker processes persistent metadata extraction jobs
// sequentially to minimize storage contention.
type Worker struct {
	rarIndexCursor         string
	rarIndexAttempts       map[string]rarIndexAttempt
	realityDiscoveryNext   time.Time
	realityDiscoveryCursor string
	catalogClassifyCursor  string
	catalogClassifyNext    time.Time
	locationCursor         string
	locationNext           time.Time
	offlineProvider        *offline.Provider
	offlineCursor          string
	offlineNext            time.Time
	db                     *sql.DB
	loreSync               *lore.Synchronizer
	catalogSync            *catalog.Synchronizer
	chronologyNext         time.Time
}

// SetLoreSynchronizer configures optional local lore
// discovery before the metadata worker starts.
func (w *Worker) SetLoreSynchronizer(
	synchronizer *lore.Synchronizer,
) {
	w.loreSync = synchronizer
}

// New constructs a metadata worker without starting it.
func New(db *sql.DB) *Worker {
	return &Worker{db: db}
}

// Run processes metadata jobs until cancellation.
//
// Active extraction may finish during graceful shutdown.
// New jobs are deferred during interactive reading.
func (w *Worker) Run(ctx context.Context) {
	var nextSchedule time.Time

	for ctx.Err() == nil {
		if activity.Reader.Busy() {
			if !wait(ctx, PollInterval) {
				return
			}

			continue
		}

		if time.Now().After(nextSchedule) {
			w.scheduleContext(ctx)
			nextSchedule = time.Now().Add(ScheduleInterval)
		}

		if ctx.Err() != nil {
			return
		}

		if activity.Reader.Busy() {
			continue
		}

		if !activity.Background.TryBeginMetadata() {
			if !wait(ctx, PollInterval) {
				return
			}

			continue
		}

		if ctx.Err() != nil || activity.Reader.Busy() {
			activity.Background.EndMetadata()
			continue
		}

		job, err := database.ClaimMetadataJob(
			w.db, metadata.ParserVersion,
		)

		if err != nil {
			activity.Background.EndMetadata()

			if !errors.Is(err, sql.ErrNoRows) {
				log.Printf("Metadata queue claim: %v", err)
			}

			if !wait(ctx, PollInterval) {
				return
			}

			continue
		}

		processErr := w.process(job)
		activity.Background.EndMetadata()

		if err := processErr; err != nil {
			log.Printf(
				"Metadata job %d failed: %v",
				job.ID, err,
			)

			if updateErr := database.FailMetadataJob(
				w.db, job, err.Error(),
			); updateErr != nil {
				log.Printf(
					"Metadata queue failure update: %v",
					updateErr,
				)
			}
		}
	}
}

// scheduleContext allows catalog installation to stop
// when the server begins shutting down.
func (w *Worker) scheduleContext(ctx context.Context) {
	w.indexMissingRARArchives(ctx)
	w.synchronizeLore()
	w.synchronizeCatalog(ctx)
	w.enrichOffline(ctx)
	w.discoverOfflineRealities(ctx)
	w.reconcileChronology()
	w.reconcileCatalog()
	repaired, err := database.ReconcileMetadataJobs(
		w.db, metadata.ParserVersion,
	)

	if err != nil {
		log.Printf("Metadata queue reconcile: %v", err)
	} else if repaired > 0 {
		log.Printf("Metadata extraction repaired: %d jobs", repaired)
	}

	if err := database.PruneMetadataJobs(
		w.db, metadata.ParserVersion,
	); err != nil {
		log.Printf("Metadata queue prune: %v", err)
	}

	count, err := database.ScheduleMetadataJobs(
		w.db, metadata.ParserVersion,
	)

	if err != nil {
		log.Printf("Metadata queue schedule: %v", err)
		return
	}

	if count > 0 {
		log.Printf(
			"Metadata extraction scheduled: %d books",
			count,
		)
	}
}

// process validates a claimed archive, extracts metadata
// and atomically publishes its proposed series assignment.
func (w *Worker) process(
	job database.MetadataJob,
) error {
	book, err := database.GetBook(
		w.db, job.BookID,
	)

	if err != nil {
		return err
	}

	if book.Modified != job.Modified ||
		book.Size != job.Size {
		return fmt.Errorf("metadata job source changed")
	}

	prepared, err := metadata.PrepareAuthorizedMetadata(
		w.db, book,
	)

	if err != nil {
		return err
	}

	return database.CompleteMetadataJob(
		w.db,
		job,
		prepared.Metadata,
		prepared.Context,
		prepared.Series,
	)
}

// wait pauses an idle worker while allowing immediate
// cancellation during server shutdown.
func wait(
	ctx context.Context,
	duration time.Duration,
) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// reconcileChronology refreshes outdated local chronology
// matches while respecting interactive reader activity.
func (w *Worker) reconcileChronology() {
	if activity.Reader.Busy() || time.Now().Before(w.chronologyNext) {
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
	count, err := database.ReconcileChronologyMatches(w.db)

	// The database answers nobody else meanwhile, so slow servers
	// must not repeat this for every single linked comic.
	w.chronologyNext = time.Now().Add(30 * time.Since(started))

	if err != nil {
		log.Printf("Chronology reconciliation: %v", err)
	} else if count > 0 {
		log.Printf(
			"Chronology placements reconciled: %d in %s",
			count, time.Since(started).Round(time.Millisecond),
		)
	}
}

// synchronizeLore performs one bounded lore scheduling pass
// using the existing background activity coordinator.
func (w *Worker) synchronizeLore() {
	if w.loreSync == nil ||
		!w.loreSync.Ready(time.Now()) ||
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

	result, err := w.loreSync.Step(time.Now())

	if err != nil {
		log.Printf("Lore synchronization: %v", err)
		return
	}

	if result != nil && !result.Skipped {
		log.Printf(
			"Lore pack imported: %s (%d entries)",
			result.Kind,
			result.Imported,
		)
	}
}

// reconcileCatalog refreshes invalidated catalog matches
// using the existing background activity coordinator.
func (w *Worker) reconcileCatalog() {
	if activity.Reader.Busy() {
		return
	}

	if !activity.Background.TryBeginMetadata() {
		return
	}

	defer activity.Background.EndMetadata()

	if activity.Reader.Busy() {
		return
	}

	var pending bool

	err := w.db.QueryRow(`
SELECT dirty = 1 AND EXISTS (
    SELECT 1 FROM catalog_reading_lists
)
FROM catalog_matching_state
WHERE id = 1
`).Scan(&pending)

	if err != nil {
		log.Printf("Catalog state: %v", err)
		return
	}

	if !pending || activity.Reader.Busy() {
		return
	}

	result, err := database.ReconcileCatalogMatches(w.db)

	if err != nil {
		log.Printf("Catalog reconciliation: %v", err)
		return
	}

	if !result.Skipped {
		log.Printf(
			"Catalog reconciled: %d matched, %d ambiguous, %d uncertain",
			result.Matched,
			result.Ambiguous,
			result.Uncertain,
		)
	}
}

// SetCatalogSynchronizer configures optional external
// catalog discovery before the worker starts.
func (w *Worker) SetCatalogSynchronizer(
	synchronizer *catalog.Synchronizer,
) {
	w.catalogSync = synchronizer
}

// synchronizeCatalog checks the configured external
// catalog while respecting interactive reading activity.
func (w *Worker) synchronizeCatalog(ctx context.Context) {
	if w.catalogSync == nil ||
		!w.catalogSync.Ready(time.Now()) ||
		ctx.Err() != nil ||
		activity.Reader.Busy() {
		return
	}

	if !activity.Background.TryBeginMetadata() {
		return
	}

	defer activity.Background.EndMetadata()

	if activity.Reader.Busy() || ctx.Err() != nil {
		return
	}

	result, err := w.catalogSync.Step(
		ctx, time.Now(),
		func() bool {
			return activity.Reader.Busy()
		},
	)

	if errors.Is(err, catalog.ErrReaderActive) ||
		errors.Is(err, context.Canceled) {
		return
	}

	if err != nil {
		log.Printf("Catalog synchronization: %v", err)
		return
	}

	if result != nil && !result.Skipped {
		log.Printf(
			"Catalog indexed: %d lists, %d positions, %d distinct identities",
			result.Lists,
			result.Entries,
			result.UniqueComics,
		)
	}
}
