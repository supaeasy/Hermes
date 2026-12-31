// Package coverqueue manages persistent background cover generation.
package coverqueue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hermes/internal/activity"
	"hermes/internal/archive"
	"hermes/internal/database"
	"hermes/internal/thumbnail"
)

// DefaultWorkers reserves resources for interactive reading
// by limiting background generation to two workers initially.
const DefaultWorkers = 2

// MaxWorkers limits background generation concurrency.
const MaxWorkers = 8

// PollInterval controls how frequently idle workers
// check for newly queued cover generation jobs.
const PollInterval = 500 * time.Millisecond

// Pool manages background workers associated with a
// persistent SQLite cover generation queue.
type Pool struct {
	db      *sql.DB
	workers int
	wg      sync.WaitGroup
}

// New constructs a background worker pool without starting it.
// Invalid worker counts fall back to DefaultWorkers.
func New(db *sql.DB, workers int) *Pool {
	if workers < 1 || workers > MaxWorkers {
		workers = DefaultWorkers
	}

	return &Pool{
		db:      db,
		workers: workers,
	}
}

// Run starts the workers and blocks until they have stopped.
// The caller must ensure exclusive ownership of the queue
// and invoke Run only once per pool.
//
// Cancellation stops new work from being claimed while
// allowing active generation tasks to finish.
func (p *Pool) Run(ctx context.Context) {
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)

		go func() {
			defer p.wg.Done()
			p.worker(ctx)
		}()
	}

	p.wg.Wait()
}

// worker repeatedly claims persistent jobs until cancellation.
// Idle workers wait before polling again to avoid busy loops.
func (p *Pool) worker(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}

		// Give interactive reading priority over new cover jobs.
		if Generation.Paused() || activity.Reader.Busy() {
			timer := time.NewTimer(PollInterval)

			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			continue
		}

		if !activity.Background.TryBeginCover() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(PollInterval):
			}

			continue
		}

		if ctx.Err() != nil ||
			Generation.Paused() ||
			activity.Reader.Busy() {
			activity.Background.EndCover()
			continue
		}

		job, err := database.ClaimCoverJob(p.db)

		if err != nil {
			activity.Background.EndCover()

			if !errors.Is(err, sql.ErrNoRows) {
				log.Printf("Cover queue claim: %v", err)
			}

			timer := time.NewTimer(PollInterval)

			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			continue
		}

		p.process(job)
		activity.Background.EndCover()
	}
}

// process generates a cover and persists the result
// using the claimed job's attempt number.
func (p *Pool) process(job database.CoverJob) {
	originalJob := job
	resolved, err := authorizeJob(p.db, originalJob)

	if err == nil {
		job.Path = resolved.Path

		err = generateAuthorizedChecked(
			job,
			archive.AuthorizedSource{
				Path:      resolved.Path,
				RootPath:  resolved.RootPath,
				LibraryID: resolved.LibraryID,
			},
			func() error {
				current, err := authorizeJob(p.db, originalJob)
				if err != nil {
					return err
				}

				if current != resolved {
					return fmt.Errorf("authorized archive path changed")
				}

				return nil
			})
	}

	if err != nil {
		log.Printf(
			"Cover of %s failed: %v",
			originalJob.Path, err,
		)

		if updateErr := database.FailCoverJob(
			p.db,
			job.ID,
			job.Attempts,
			err.Error(),
		); updateErr != nil {
			log.Printf("Cover queue failure update: %v", updateErr)
		}

		return
	}

	if err := database.CompleteCoverJob(
		p.db,
		job.ID,
		job.Attempts,
	); err != nil {
		log.Printf("Cover queue completion update: %v", err)
	}
}

// generate reuses an existing cached cover or creates one.
// Background workers open archives independently to avoid
// evicting archives from the interactive reader's cache.
func generate(job database.CoverJob) error {
	return generateChecked(job, nil)
}

// generateChecked stages a cover and optionally revalidates
// library authorization immediately before atomic publication.
func generateChecked(
	job database.CoverJob,
	beforePublish func() error,
) error {
	return generateAuthorizedChecked(
		job, archive.AuthorizedSource{}, beforePublish,
	)
}

func generateAuthorizedChecked(
	job database.CoverJob,
	source archive.AuthorizedSource,
	beforePublish func() error,
) error {

	destination := thumbnail.CoverPath(
		job.BookID,
		job.Modified,
		job.Size,
	)

	release := thumbnail.CoverLocks.Acquire(destination)
	defer release()

	if thumbnail.CoverExists(destination) {
		return nil
	}

	if err := validateSource(job); err != nil {
		return err
	}

	var book archive.Book
	var err error

	if source.RootPath != "" {
		book, err = archive.OpenAuthorized(
			source, job.Size, job.Modified,
		)
	} else {
		if beforePublish != nil {
			return fmt.Errorf("missing archive authorization")
		}

		book, err = archive.Open(job.Path)
	}
	if err != nil {
		return err
	}

	defer book.Close()

	// Stage the cover on the same filesystem for atomic publication.
	directory := filepath.Dir(destination)

	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}

	staging, err := os.MkdirTemp(directory, ".cover-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	stagedCover := filepath.Join(staging, "cover.jpg")

	if err := thumbnail.GenerateFromBook(
		book, stagedCover,
	); err != nil {
		return err
	}

	// Never publish a newly generated cover if its source changed.
	if err := validateSource(job); err != nil {
		return err
	}

	if beforePublish != nil {
		if err := beforePublish(); err != nil {
			return err
		}
	}

	return os.Rename(stagedCover, destination)
}
