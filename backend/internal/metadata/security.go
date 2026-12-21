package metadata

import (
	"database/sql"
	"errors"
	"fmt"

	"hermes/internal/archive"
	"hermes/internal/database"
	"hermes/internal/librarysecurity"
)

// PrepareAuthorizedMetadata prepares metadata and series
// membership for a current, authorized library archive.
//
// Library ownership and source identity are checked before
// extraction and revalidated after processing.
func PrepareAuthorizedMetadata(
	db *sql.DB,
	book database.BookRecord,
) (PreparedMetadata, error) {
	authorized, err := librarysecurity.AuthorizeArchive(
		db, book,
	)

	if err != nil {
		return PreparedMetadata{}, fmt.Errorf(
			"authorize metadata extraction: %w", err,
		)
	}

	if err := librarysecurity.ValidateArchiveSource(
		authorized.Path,
		book.Modified,
		book.Size,
	); err != nil {
		return PreparedMetadata{}, err
	}

	resolvedBook := book
	resolvedBook.Path = authorized.Path

	extracted, err := extractBookMetadataWithReader(
		resolvedBook,
		func() ([]byte, error) {
			return archive.ReadAuthorizedComicInfo(
				archive.AuthorizedSource{
					Path:      authorized.Path,
					RootPath:  authorized.RootPath,
					LibraryID: authorized.LibraryID,
				},
				book.Size, book.Modified,
			)
		},
	)
	if err != nil {
		return PreparedMetadata{}, err
	}

	match, err := database.GetCoverMatch(db, book)
	if err == nil {
		applyCoverMatch(&extracted, match)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return PreparedMetadata{}, err
	}

	details, err := database.GetBookDetails(db, book)
	if err == nil {
		applyDetails(&extracted, details)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return PreparedMetadata{}, err
	}

	prepared, err := PrepareSeriesAssignment(
		authorized.LibraryID,
		resolvedBook.RelativePath,
		extracted,
	)

	if err != nil {
		return PreparedMetadata{}, err
	}

	// Revalidate authorization after archive processing.
	current, err := librarysecurity.AuthorizeArchive(
		db, book,
	)

	if err != nil {
		return PreparedMetadata{}, err
	}

	if current.Path != authorized.Path ||
		current.LibraryID != authorized.LibraryID {
		return PreparedMetadata{}, fmt.Errorf(
			"archive authorization changed during extraction",
		)
	}

	// Reject results if the source changed during extraction.
	if err := librarysecurity.ValidateArchiveSource(
		current.Path,
		book.Modified,
		book.Size,
	); err != nil {
		return PreparedMetadata{}, err
	}

	return prepared, nil
}
