package librarysecurity

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"hermes/internal/database"
)

// AuthorizedArchive represents a current archive resolved
// within its registered and permitted library directory.
type AuthorizedArchive struct {
	RootPath  string
	Path      string
	LibraryID string
}

// AuthorizeArchive verifies library ownership, permitted
// root containment, source identity and archive availability.
//
// The returned path is canonical and suitable for read-only
// archive processing.
func AuthorizeArchive(
	db *sql.DB,
	book database.BookRecord,
) (AuthorizedArchive, error) {
	var root string
	var storedPath string
	var relativePath string
	var libraryID string

	err := db.QueryRow(`
SELECT l.root_path, b.path, b.relative_path, b.library_id
FROM books b
JOIN libraries l ON l.id = b.library_id
WHERE b.id = ?
  AND b.available = 1
  AND b.modified = ?
  AND b.size = ?
  AND lower(b.format) IN ('cbz', 'cbr', 'pdf')
`,
		book.ID,
		book.Modified,
		book.Size,
	).Scan(
		&root,
		&storedPath,
		&relativePath,
		&libraryID,
	)

	if err != nil {
		return AuthorizedArchive{}, err
	}

	allowedRoot, err := ValidateAllowedRoot(root)
	if err != nil {
		return AuthorizedArchive{}, err
	}

	if filepath.Clean(root) != allowedRoot {
		return AuthorizedArchive{}, fmt.Errorf(
			"registered library root changed",
		)
	}

	if !filepath.IsAbs(storedPath) {
		return AuthorizedArchive{}, fmt.Errorf(
			"absolute archive path required",
		)
	}

	if filepath.Clean(storedPath) != filepath.Clean(book.Path) {
		return AuthorizedArchive{}, fmt.Errorf(
			"archive path changed",
		)
	}

	if book.RelativePath != "" &&
		relativePath != book.RelativePath {
		return AuthorizedArchive{}, fmt.Errorf(
			"relative archive path changed",
		)
	}

	resolved, err := filepath.EvalSymlinks(storedPath)
	if err != nil {
		return AuthorizedArchive{}, err
	}

	resolved = filepath.Clean(resolved)

	if !DirectoryContains(allowedRoot, resolved) {
		return AuthorizedArchive{}, fmt.Errorf(
			"archive is outside its authorized library",
		)
	}

	return AuthorizedArchive{
		Path:      resolved,
		RootPath:  allowedRoot,
		LibraryID: libraryID,
	}, nil
}

// ValidateArchiveSource verifies that an archive remains
// a regular file with its expected size and modification time.
func ValidateArchiveSource(
	filename string,
	modified int64,
	size int64,
) error {
	info, err := os.Stat(filename)
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("archive is not a regular file")
	}

	if info.Size() != size ||
		info.ModTime().UnixNano() != modified {
		return fmt.Errorf("archive source changed")
	}

	return nil
}
