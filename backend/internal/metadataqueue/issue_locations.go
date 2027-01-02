package metadataqueue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"hermes/internal/activity"
	"hermes/internal/archive"
	"hermes/internal/database"
	"hermes/internal/librarysecurity"
	"hermes/internal/metadata"
)

const (
	locationScanInterval  = 2 * time.Second
	locationRetryInterval = 5 * time.Minute
)

// detectCollectedLocations inspects at most one unchanged
// collected archive per invocation.
//
// Completed scans are persisted. Failed inspections are
// retried on a subsequent pass without blocking other books.
func (w *Worker) detectCollectedLocations(
	ctx context.Context,
) {
	if ctx.Err() != nil ||
		time.Now().Before(w.locationNext) ||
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

	w.locationNext = time.Now().Add(locationScanInterval)

	var id string
	var pageCount int

	err := w.db.QueryRowContext(ctx, `
SELECT b.id, b.page_count
FROM collected_editions ce
JOIN books b ON b.id = ce.book_id
JOIN libraries l ON l.id = b.library_id
LEFT JOIN collected_location_scans scan
    ON scan.book_id = b.id
WHERE b.available = 1
  AND l.type IN ('comics', 'mixed')
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
  AND b.page_count > 0
  AND b.modified = ce.source_modified
  AND b.size = ce.source_size
  AND (
      scan.book_id IS NULL
      OR scan.source_modified <> b.modified
      OR scan.source_size <> b.size
      OR scan.detector_version <> ?
  )
  AND b.id > ?
ORDER BY b.id
LIMIT 1
`, database.IssueLocationDetectorVersion,
		w.locationCursor,
	).Scan(&id, &pageCount)

	if errors.Is(err, sql.ErrNoRows) {
		w.locationCursor = ""
		w.locationNext = time.Now().Add(locationRetryInterval)
		return
	}

	if err != nil {
		if ctx.Err() == nil {
			log.Printf("Issue location discovery: %v", err)
		}

		w.locationNext = time.Now().Add(locationRetryInterval)
		return
	}

	if activity.Reader.Busy() {
		return
	}

	w.locationCursor = id
	started := time.Now()

	count, err := w.inspectCollectedLocations(
		ctx, id, pageCount,
	)

	if err != nil {
		if ctx.Err() == nil {
			log.Printf(
				"Issue location inspection %s: %v",
				id, err,
			)
		}

		return
	}

	log.Printf(
		"Issue location scan: %s, %d locations, %s",
		id, count, time.Since(started),
	)
}

// loadLocationSnapshot reads the current original issue
// identities and existing legacy page offsets.
func loadLocationSnapshot(
	ctx context.Context,
	db *sql.DB,
	book database.BookRecord,
) (
	database.CollectedLocationSnapshot,
	[]database.CollectedIssue,
	error,
) {
	snapshot := database.CollectedLocationSnapshot{
		BookID:         book.ID,
		SourceModified: book.Modified,
		SourceSize:     book.Size,
	}

	rows, err := db.QueryContext(ctx, `
SELECT ci.position, ci.reference_json, ci.page_start
FROM collected_edition_issues ci
JOIN collected_editions ce
    ON ce.book_id = ci.book_id
WHERE ci.book_id = ?
  AND ce.source_modified = ?
  AND ce.source_size = ?
ORDER BY ci.position
LIMIT 2001
`, book.ID, book.Modified, book.Size)

	if err != nil {
		return snapshot, nil, err
	}

	defer rows.Close()

	issues := make([]database.CollectedIssue, 0)

	for rows.Next() {
		var position int
		var encoded string
		var issue database.CollectedIssue

		if err := rows.Scan(
			&position,
			&encoded,
			&issue.PageStart,
		); err != nil {
			return snapshot, nil, err
		}

		if position != len(issues)+1 ||
			len(issues) >= 2000 {
			return snapshot, nil,
				fmt.Errorf("invalid collected issue positions")
		}

		if err := json.Unmarshal(
			[]byte(encoded), &issue.Comic,
		); err != nil {
			return snapshot, nil, err
		}

		snapshot.References = append(
			snapshot.References, encoded,
		)

		issues = append(issues, issue)
	}

	if err := rows.Err(); err != nil {
		return snapshot, nil, err
	}

	if len(issues) == 0 {
		return snapshot, nil,
			fmt.Errorf("collection contents unavailable")
	}

	return snapshot, issues, nil
}

// inspectCollectedLocations authorizes an archive,
// inspects its metadata and publishes current evidence.
//
// No image streams are opened. Bookmark-only locations
// are withheld until their indexing convention can be
// independently established.
func (w *Worker) inspectCollectedLocations(
	ctx context.Context,
	id string,
	expectedPageCount int,
) (int, error) {
	book, err := database.GetBook(w.db, id)

	if err != nil {
		return 0, err
	}

	authorized, err := librarysecurity.AuthorizeArchive(
		w.db, book,
	)

	if err != nil {
		return 0, err
	}

	if err := librarysecurity.ValidateArchiveSource(
		authorized.Path,
		book.Modified,
		book.Size,
	); err != nil {
		return 0, err
	}

	snapshot, issues, err := loadLocationSnapshot(
		ctx, w.db, book,
	)

	if err != nil {
		return 0, err
	}

	if ctx.Err() != nil {
		return 0, ctx.Err()
	}

	if activity.Reader.Busy() {
		return 0, fmt.Errorf("reader active")
	}

	indexed, err := archive.OpenAuthorized(
		archive.AuthorizedSource{
			Path:      authorized.Path,
			RootPath:  authorized.RootPath,
			LibraryID: authorized.LibraryID,
		},
		book.Size, book.Modified,
	)

	if err != nil {
		return 0, err
	}

	defer indexed.Close()

	if indexed.PageCount() != expectedPageCount {
		return 0, fmt.Errorf("archive page count changed")
	}

	folders, err := metadata.DetectIssueBoundaries(
		ctx, indexed, issues,
	)

	if err != nil {
		return 0, err
	}

	boundaries := folders

	// For CBZ archives, use embedded bookmarks to
	// corroborate explicit folder evidence.
	//
	// Do not traverse solid RAR archives for optional XML.
	if archive.IsCBZ(indexed) &&
		len(folders) > 0 &&
		!activity.Reader.Busy() &&
		ctx.Err() == nil {

		data, readErr := archive.ReadOpenedComicInfo(indexed)

		if readErr == nil {
			order, orderErr := archive.VerifyOpenedPageOrder(ctx, indexed)

			if orderErr != nil {
				return 0, orderErr
			}

			if order.Matches {
				bookmarks, err := metadata.DetectIssueBookmarks(
					ctx,
					data,
					indexed.PageCount(),
					issues,
				)

				if err == nil {
					// Only use bookmark evidence for issues
					// already identified by their filenames.
					known := make(map[int]bool)

					for _, folder := range folders {
						known[folder.Position] = true
					}

					corroboration := make(
						[]metadata.IssueBoundary, 0,
					)

					for _, bookmark := range bookmarks {
						if known[bookmark.Position] {
							corroboration = append(
								corroboration, bookmark,
							)
						}
					}

					boundaries =
						metadata.MergeIssueBoundaryEvidence(
							folders, corroboration,
						)
				}
			}
		}
	}

	locations := make(
		[]database.CollectedIssueLocation,
		0, len(boundaries),
	)

	for _, boundary := range boundaries {
		location := database.CollectedIssueLocation{
			Position:  boundary.Position,
			PageStart: boundary.PageStart,
			Evidence:  boundary.Evidence,
		}

		if boundary.CoverPage > 0 {
			cover := boundary.CoverPage
			location.CoverPage = &cover
		}

		locations = append(locations, location)
	}

	if err := ctx.Err(); err != nil {
		return 0, err
	}

	// Revalidate archive authorization and file identity
	// before publishing any detected page locations.
	current, err := librarysecurity.AuthorizeArchive(
		w.db, book,
	)

	if err != nil {
		return 0, err
	}

	if current.Path != authorized.Path ||
		current.LibraryID != authorized.LibraryID {
		return 0, fmt.Errorf("archive authorization changed")
	}

	if err := librarysecurity.ValidateArchiveSource(
		current.Path,
		book.Modified,
		book.Size,
	); err != nil {
		return 0, err
	}

	if activity.Reader.Busy() {
		return 0, fmt.Errorf("reader active")
	}

	if err := database.SaveCollectedIssueLocations(
		ctx, w.db, snapshot, locations,
	); err != nil {
		return 0, err
	}

	return len(locations), nil
}
