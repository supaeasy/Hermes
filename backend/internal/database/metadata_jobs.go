package database

import (
	"database/sql"
	"fmt"
)

// MetadataJob represents a persistent extraction task
// associated with an archive and parser version.
type MetadataJob struct {
	ID            int64
	BookID        string
	Modified      int64
	Size          int64
	ParserVersion int
	Attempts      int
}

// ScheduleMetadataJobs schedules available archives for
// the current extraction algorithm.
//
// Existing jobs are preserved to prevent unnecessary
// processing and repeated retries of failed archives.
func ScheduleMetadataJobs(
	db *sql.DB,
	version int,
) (int64, error) {
	if version < 1 {
		return 0, fmt.Errorf("invalid parser version")
	}

	result, err := db.Exec(`
INSERT INTO metadata_jobs (
    book_id, modified, size, parser_version
)
SELECT b.id, b.modified, b.size, ?
FROM books b
JOIN libraries l ON l.id = b.library_id
WHERE b.available = 1
  AND l.root_path != ''
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
ON CONFLICT(book_id, modified, size, parser_version)
DO NOTHING
`, version)

	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// ClaimMetadataJob atomically claims the next available
// extraction task for the current parser version.
//
// Returns sql.ErrNoRows when no eligible task remains.
func ClaimMetadataJob(
	db *sql.DB,
	version int,
) (MetadataJob, error) {
	var job MetadataJob

	err := db.QueryRow(`
UPDATE metadata_jobs
SET status = 'running',
    attempts = attempts + 1,
    started_at = unixepoch(),
    updated_at = unixepoch()
WHERE id = (
    SELECT j.id
    FROM metadata_jobs j
    JOIN books b ON b.id = j.book_id
    WHERE j.status = 'pending'
      AND j.parser_version = ?
      AND b.available = 1
      AND b.modified = j.modified
      AND b.size = j.size
      AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
    ORDER BY j.id
    LIMIT 1
)
RETURNING
    id,
    book_id,
    modified,
    size,
    parser_version,
    attempts
`, version).Scan(
		&job.ID,
		&job.BookID,
		&job.Modified,
		&job.Size,
		&job.ParserVersion,
		&job.Attempts,
	)

	return job, err
}

// RecoverMetadataJobs returns interrupted extraction
// tasks to the pending state.
//
// Must only run during exclusive server startup.
func RecoverMetadataJobs(db *sql.DB) error {
	_, err := db.Exec(`
UPDATE metadata_jobs
SET status = 'pending',
    started_at = NULL,
    updated_at = unixepoch()
WHERE status = 'running'
`)

	return err
}

// FailMetadataJob records an extraction failure without
// allowing an older attempt to overwrite newer job state.
func FailMetadataJob(
	db *sql.DB,
	job MetadataJob,
	reason string,
) error {
	result, err := db.Exec(`
UPDATE metadata_jobs
SET status = 'failed',
    last_error = ?,
    completed_at = unixepoch(),
    updated_at = unixepoch()
WHERE id = ?
  AND attempts = ?
  AND status = 'running'
`, reason, job.ID, job.Attempts)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return fmt.Errorf("metadata job attempt is no longer current")
	}

	return nil
}

// PruneMetadataJobs removes inactive jobs associated with
// obsolete parser versions or outdated source archives.
//
// Active jobs are retained until their worker finishes.
func PruneMetadataJobs(
	db *sql.DB,
	version int,
) error {
	_, err := db.Exec(`
DELETE FROM metadata_jobs
WHERE status != 'running'
AND (
    parser_version < ?
    OR NOT EXISTS (
        SELECT 1
        FROM books b
        WHERE b.id = metadata_jobs.book_id
          AND b.modified = metadata_jobs.modified
          AND b.size = metadata_jobs.size
          AND b.available = 1
          AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
    )
)
`, version)

	return err
}

// RetryFailedMetadataJobs schedules failed extraction
// tasks for another explicit processing attempt.
func RetryFailedMetadataJobs(
	db *sql.DB,
	version int,
) (int64, error) {
	result, err := db.Exec(`
UPDATE metadata_jobs
SET status = 'pending',
    last_error = '',
    started_at = NULL,
    completed_at = NULL,
    updated_at = unixepoch()
WHERE status = 'failed'
  AND parser_version = ?
  AND EXISTS (
      SELECT 1
      FROM books b
      WHERE b.id = metadata_jobs.book_id
        AND b.modified = metadata_jobs.modified
        AND b.size = metadata_jobs.size
        AND b.available = 1
        AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  )
`, version)

	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}
