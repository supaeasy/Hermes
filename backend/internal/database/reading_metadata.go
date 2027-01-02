package database

import "fmt"

// saveReadingMetadata persists embedded reading-order
// information using the current metadata transaction.
//
// Stale archive identities are rejected.
func saveReadingMetadata(
	executor metadataExecutor,
	metadata BookMetadata,
) error {
	result, err := executor.Exec(`
INSERT INTO book_reading_metadata (
    book_id,
    alternate_series,
    alternate_number,
    alternate_count,
    story_arc_number,
    series_group,
    web_reference,
    source_modified,
    source_size
)
SELECT
    id, ?, ?, ?, ?, ?, ?, modified, size
FROM books
WHERE id = ?
  AND available = 1
  AND modified = ?
  AND size = ?

ON CONFLICT(book_id) DO UPDATE SET
    alternate_series = excluded.alternate_series,
    alternate_number = excluded.alternate_number,
    alternate_count = excluded.alternate_count,
    story_arc_number = excluded.story_arc_number,
    series_group = excluded.series_group,
    web_reference = excluded.web_reference,
    source_modified = excluded.source_modified,
    source_size = excluded.source_size,
    updated_at = unixepoch()
`,
		metadata.AlternateSeries,
		metadata.AlternateNumber,
		metadata.AlternateCount,
		metadata.StoryArcNumber,
		metadata.SeriesGroup,
		metadata.WebReference,
		metadata.BookID,
		metadata.SourceModified,
		metadata.SourceSize,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return fmt.Errorf("reading metadata source is stale or unavailable")
	}

	return nil
}
