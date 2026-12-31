package database

import "database/sql"

// CoverJob represents a persistent cover generation task
// associated with a specific version of a source archive.
type CoverJob struct {
	ID       int64
	BookID   string
	Path     string
	Modified int64
	Size     int64
	Priority int
	Attempts int
}

// EnqueueCoverJob schedules an available comic archive for
// cover generation using its current source identity.
//
// Existing pending jobs retain the highest requested priority.
// Running and completed jobs are not duplicated.
func EnqueueCoverJob(
	db *sql.DB,
	bookID string,
	priority int,
) error {
	_, err := db.Exec(`
INSERT INTO cover_jobs (
    book_id, modified, size, priority
)
SELECT id, modified, size, ?
FROM books
WHERE id = ?
  AND available = 1
  AND lower(format) IN ('cbz', 'cbr', 'pdf')
ON CONFLICT(book_id, modified, size)
DO UPDATE SET
    priority = MAX(cover_jobs.priority, excluded.priority),
    updated_at = unixepoch()
WHERE cover_jobs.status = 'pending'
`, priority, bookID)

	return err
}

// ClaimCoverJob atomically claims the highest-priority
// pending job whose source archive is still available
// and matches the queued file identity.
//
// Returns sql.ErrNoRows when no eligible job remains.
func ClaimCoverJob(db *sql.DB) (CoverJob, error) {
	var job CoverJob

	err := db.QueryRow(`
UPDATE cover_jobs
SET status = 'running',
    attempts = attempts + 1,
    started_at = unixepoch(),
    updated_at = unixepoch()
WHERE id = (
    SELECT j.id
    FROM cover_jobs j
    JOIN books b ON b.id = j.book_id
    WHERE j.status = 'pending'
      AND b.available = 1
      AND b.modified = j.modified
      AND b.size = j.size
      AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
    ORDER BY j.priority DESC, j.id ASC
    LIMIT 1
)
RETURNING
    id,
    book_id,
    (SELECT path FROM books WHERE books.id = cover_jobs.book_id),
    modified,
    size,
    priority,
    attempts
`).Scan(
		&job.ID,
		&job.BookID,
		&job.Path,
		&job.Modified,
		&job.Size,
		&job.Priority,
		&job.Attempts,
	)

	return job, err
}

// CompleteCoverJob marks a claimed generation task as completed.
// The attempt number prevents an older worker from completing
// a job that has subsequently been reclaimed.
func CompleteCoverJob(
	db *sql.DB,
	jobID int64,
	attempt int,
) error {
	_, err := db.Exec(`
UPDATE cover_jobs
SET status = 'completed',
    last_error = '',
    completed_at = unixepoch(),
    updated_at = unixepoch()
WHERE id = ?
  AND attempts = ?
  AND status = 'running'
`, jobID, attempt)

	return err
}

// FailCoverJob records a generation failure for the current
// attempt without creating an unlimited automatic retry loop.
func FailCoverJob(
	db *sql.DB,
	jobID int64,
	attempt int,
	reason string,
) error {
	_, err := db.Exec(`
UPDATE cover_jobs
SET status = 'failed',
    last_error = ?,
    completed_at = unixepoch(),
    updated_at = unixepoch()
WHERE id = ?
  AND attempts = ?
  AND status = 'running'
`, reason, jobID, attempt)

	return err
}

// RecoverCoverJobs returns interrupted jobs to the pending state.
//
// Must only be called during exclusive queue startup, before
// any generation workers are active.
func RecoverCoverJobs(db *sql.DB) error {
	_, err := db.Exec(`
UPDATE cover_jobs
SET status = 'pending',
    started_at = NULL,
    updated_at = unixepoch()
WHERE status = 'running'
`)

	return err
}

// PruneStaleCoverJobs removes inactive tasks associated with
// unavailable books or obsolete source archive identities.
//
// Running tasks are retained until their worker finishes.
func PruneStaleCoverJobs(db *sql.DB) error {
	_, err := db.Exec(`
DELETE FROM cover_jobs
WHERE status != 'running'
AND NOT EXISTS (
    SELECT 1
    FROM books b
    WHERE b.id = cover_jobs.book_id
      AND b.available = 1
      AND b.modified = cover_jobs.modified
      AND b.size = cover_jobs.size
      AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
)
`)

	return err
}

// ReconcileMissingCover schedules a missing cover using its exact
// source identity. Completed jobs are reopened when their cached
// files disappear. Failed and running jobs remain unchanged.
//
// Returns true when a job is inserted or updated.
func ReconcileMissingCover(
	db *sql.DB,
	bookID string,
	modified int64,
	size int64,
	priority int,
) (bool, error) {
	result, err := db.Exec(`
INSERT INTO cover_jobs (
    book_id, modified, size, priority
)
SELECT id, modified, size, ?
FROM books
WHERE id = ?
  AND modified = ?
  AND size = ?
  AND available = 1
  AND lower(format) IN ('cbz', 'cbr', 'pdf')
ON CONFLICT(book_id, modified, size)
DO UPDATE SET
    status = 'pending',
    priority = MAX(cover_jobs.priority, excluded.priority),
    last_error = '',
    started_at = NULL,
    completed_at = NULL,
    updated_at = unixepoch()
WHERE cover_jobs.status = 'completed'
   OR (
       cover_jobs.status = 'pending'
       AND cover_jobs.priority < excluded.priority
   )
`, priority, bookID, modified, size)

	if err != nil {
		return false, err
	}

	count, err := result.RowsAffected()
	return count > 0, err
}

// CoverJobStatus represents the current state of a persistent
// cover generation task for a specific archive identity.
type CoverJobStatus struct {
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
}

// GetCoverJobStatus retrieves the generation state associated
// with an exact book identity.
//
// Returns sql.ErrNoRows when no generation job exists.
func GetCoverJobStatus(
	db *sql.DB,
	bookID string,
	modified int64,
	size int64,
) (CoverJobStatus, error) {
	var result CoverJobStatus

	err := db.QueryRow(`
SELECT status, attempts
FROM cover_jobs
WHERE book_id = ?
  AND modified = ?
  AND size = ?
`, bookID, modified, size).Scan(
		&result.Status,
		&result.Attempts,
	)

	return result, err
}

// RetryFailedCoverJobs returns failed generation tasks to
// the pending state when their source identities remain valid.
//
// Existing attempt counts are preserved for diagnostics.
// Running, pending and completed jobs remain unchanged.
//
// Returns the number of jobs scheduled for retry.
func RetryFailedCoverJobs(db *sql.DB) (int64, error) {
	result, err := db.Exec(`
UPDATE cover_jobs
SET status = 'pending',
    last_error = '',
    started_at = NULL,
    completed_at = NULL,
    updated_at = unixepoch()
WHERE status = 'failed'
AND EXISTS (
    SELECT 1
    FROM books b
    WHERE b.id = cover_jobs.book_id
      AND b.available = 1
      AND b.modified = cover_jobs.modified
      AND b.size = cover_jobs.size
      AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
)
`)

	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// CoverQueueStats summarizes generation tasks associated
// with currently available archive identities.
//
// Previously cached covers without queue records are excluded.
type CoverQueueStats struct {
	Total     int64 `json:"total"`
	Pending   int64 `json:"pending"`
	Running   int64 `json:"running"`
	Completed int64 `json:"completed"`
	Failed    int64 `json:"failed"`
}

// CoverFailure names a comic whose cover could not be generated.
type CoverFailure struct {
	BookID string `json:"bookId"`
	File   string `json:"file"`
	Error  string `json:"error"`
}

// ListCoverFailures returns the latest failed jobs of the archives
// counted by GetCoverQueueStats.
// shortcut: 100 entries, page the list if a library ever fails in bulk.
func ListCoverFailures(db *sql.DB) ([]CoverFailure, error) {
	rows, err := db.Query(`
SELECT b.id, b.relative_path, j.last_error
FROM cover_jobs j
JOIN books b ON b.id = j.book_id
WHERE j.status = 'failed'
  AND b.available = 1
  AND b.modified = j.modified
  AND b.size = j.size
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
ORDER BY j.updated_at DESC, b.relative_path
LIMIT 100
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	failures := make([]CoverFailure, 0)

	for rows.Next() {
		var f CoverFailure

		if err := rows.Scan(&f.BookID, &f.File, &f.Error); err != nil {
			return nil, err
		}

		failures = append(failures, f)
	}

	return failures, rows.Err()
}

// GetCoverQueueStats retrieves current generation statistics
// using a single database query.
//
// Obsolete archive identities and unavailable books are excluded.
func GetCoverQueueStats(db *sql.DB) (CoverQueueStats, error) {
	var stats CoverQueueStats

	err := db.QueryRow(`
SELECT
    COUNT(*),
    COALESCE(SUM(CASE WHEN j.status = 'pending' THEN 1 ELSE 0 END), 0),
    COALESCE(SUM(CASE WHEN j.status = 'running' THEN 1 ELSE 0 END), 0),
    COALESCE(SUM(CASE WHEN j.status = 'completed' THEN 1 ELSE 0 END), 0),
    COALESCE(SUM(CASE WHEN j.status = 'failed' THEN 1 ELSE 0 END), 0)
FROM cover_jobs j
JOIN books b ON b.id = j.book_id
WHERE b.available = 1
  AND b.modified = j.modified
  AND b.size = j.size
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
`).Scan(
		&stats.Total,
		&stats.Pending,
		&stats.Running,
		&stats.Completed,
		&stats.Failed,
	)

	return stats, err
}
