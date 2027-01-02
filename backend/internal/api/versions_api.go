package api

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"syscall"

	"hermes/internal/database"
	"hermes/internal/librarysecurity"
	"hermes/internal/thumbnail"
)

// bookVersions lists all files of the issue a book holds.
func (a *API) bookVersions(w http.ResponseWriter, r *http.Request) {
	book, ok := a.findBook(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	versions, err := database.BookVersionsForUser(userID(r), a.db, book.ID)
	if err != nil {
		log.Printf("Book versions: %v", err)
		writeError(w, 500, "Unable to retrieve the versions")
		return
	}

	writeJSON(w, 200, versions)
}

// deleteVersion deletes the file of a book for good. The only file of an
// issue goes only with last=true, so choosing between versions never removes
// the comic itself. With same=id the file goes only if that comic has the
// same content. Only administrators get here, see auth_http.go.
func (a *API) deleteVersion(w http.ResponseWriter, r *http.Request) {
	// A scan must not see the file and the database apart, and two
	// requests must not delete both versions.
	_ = database.WithScanLock(func() error {
		book, ok := a.findBook(w, r, r.PathValue("id"))
		if !ok {
			return nil
		}

		versions, err := database.BookVersionsForUser(userID(r), a.db, book.ID)
		if err != nil {
			log.Printf("Book versions: %v", err)
			writeError(w, 500, "Unable to retrieve the versions")
			return nil
		}

		same := r.URL.Query().Get("same")

		if same != "" {
			twin, ok := a.findBook(w, r, same)
			if !ok {
				return nil
			}

			equal, err := database.SameContent(r.Context(), a.db, book, twin)
			if err != nil {
				log.Printf("Compare files: %v", err)
				writeError(w, 500, "Unable to compare the files")
				return nil
			}

			if !equal {
				writeError(w, 409, "These files are not known to be identical")
				return nil
			}

			versions = []database.BookRecord{twin}
		}

		var kept database.BookRecord

		for _, version := range versions {
			if version.ID == book.ID {
				continue
			}

			// The version that stays must really be there.
			if librarysecurity.ValidateArchiveSource(version.Path, version.Modified, version.Size) == nil &&
				!sameFile(version.Path, book.Path) {
				kept = version
				break
			}
		}

		if kept.ID == "" && (same != "" || r.URL.Query().Get("last") != "true") {
			writeError(w, 409, "The only version of a comic cannot be deleted")
			return nil
		}

		if a.deleteFile(w, r, book, kept) {
			writeJSON(w, 200, map[string]bool{"ok": true})
		}

		return nil
	})
}

// deleteFile deletes the file of a book for good. Its progress and
// corrections go to kept, if there is one. It answers the request if that
// fails. The caller holds the scan lock.
func (a *API) deleteFile(w http.ResponseWriter, r *http.Request, book, kept database.BookRecord) bool {
	source, ok := a.authorizeReaderArchive(w, book)
	if !ok {
		return false
	}

	// Behind a link lies a file that something else may need.
	if info, err := os.Lstat(book.Path); err != nil || !info.Mode().IsRegular() {
		writeError(w, 409, "Only regular files can be deleted")
		return false
	}

	if err := os.Remove(source.Path); err != nil {
		log.Printf("Delete version: %v", err)

		if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
			writeError(w, 403, "Hermes has no write access to this folder: "+path.Dir(book.RelativePath))
		} else {
			writeError(w, 500, "Unable to delete the file")
		}

		return false
	}

	log.Printf("Deleted %s, kept %q", book.RelativePath, kept.RelativePath)
	_ = os.Remove(thumbnail.CoverPath(book.ID, book.Modified, book.Size))

	// The file is gone, even if nobody waits for the answer anymore.
	ctx := context.WithoutCancel(r.Context())

	var err error
	if kept.ID == "" {
		err = database.MarkBookMissing(ctx, a.db, book.ID)
	} else {
		err = database.DeleteVersion(ctx, a.db, book.ID, kept.ID)
	}

	if err != nil {
		log.Printf("Delete version: %v", err)
		writeError(w, 500, "The file is deleted, but the library was not updated. Scan the library.")
		return false
	}

	return true
}
