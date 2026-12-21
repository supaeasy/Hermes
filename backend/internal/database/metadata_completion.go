package database

import (
	"database/sql"
	"fmt"
)

// CompleteMetadataJob atomically publishes extracted
// metadata, series context and optional series membership
// while completing the current extraction job.
//
// Invalid, stale or superseded job attempts cannot publish
// metadata or overwrite completed extraction results.
func CompleteMetadataJob(
	db *sql.DB,
	job MetadataJob,
	metadata BookMetadata,
	context BookSeriesContext,
	series *SeriesRecord,
) error {
	if job.BookID != metadata.BookID ||
		job.BookID != context.BookID ||
		job.Modified != metadata.SourceModified ||
		job.Size != metadata.SourceSize {
		return fmt.Errorf("metadata job source identity mismatch")
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}

	defer tx.Rollback()

	result, err := tx.Exec(`
UPDATE metadata_jobs
SET status = 'completed',
    last_error = '',
    completed_at = unixepoch(),
    updated_at = unixepoch()
WHERE id = ?
  AND book_id = ?
  AND modified = ?
  AND size = ?
  AND parser_version = ?
  AND attempts = ?
  AND status = 'running'
  AND EXISTS (
      SELECT 1
      FROM books b
      WHERE b.id = metadata_jobs.book_id
        AND b.available = 1
        AND b.modified = metadata_jobs.modified
        AND b.size = metadata_jobs.size
        AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  )
`,
		job.ID,
		job.BookID,
		job.Modified,
		job.Size,
		job.ParserVersion,
		job.Attempts,
	)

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

	if err := savePreparedMetadata(
		tx, metadata, context, series,
	); err != nil {
		return err
	}

	return tx.Commit()
}
