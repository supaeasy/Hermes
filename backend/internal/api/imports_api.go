package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"slices"

	"hermes/internal/database"
	"hermes/internal/librarysecurity"
	"hermes/internal/organize"
)

// AskForImports offers decisions on new comics that the library already
// holds. Call it before the HTTP server starts, if comics are organized.
func (a *API) AskForImports() { a.organizing = true }

func (a *API) waitingImports(ctx context.Context) ([]organize.Import, error) {
	if !a.organizing {
		return nil, nil
	}

	return organize.Waiting(ctx, a.db)
}

type importedComic struct {
	Book     database.BookRecord `json:"book"`
	Existing []existingComic     `json:"existing"`
}

type existingComic struct {
	Book database.BookRecord `json:"book"`
	// Same is true if the content was compared and is the same.
	Same bool `json:"same"`
}

// listImports lists the new comics that wait for a decision. Only
// administrators get here, see auth_http.go.
func (a *API) listImports(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	result, err := a.importedComics(r)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("Imports: %v", err)
		}
		writeError(w, 500, "Unable to look for new comics")
		return
	}

	writeJSON(w, 200, result)
}

func (a *API) importedComics(r *http.Request) ([]importedComic, error) {
	result := []importedComic{}

	imports, err := a.waitingImports(r.Context())
	if err != nil {
		return result, err
	}

	for _, i := range imports {
		book, err := database.GetBookForUser(userID(r), a.db, i.Book.ID)
		if err != nil {
			return result, err
		}

		comic := importedComic{Book: book}

		for _, id := range i.Existing {
			existing, err := database.GetBookForUser(userID(r), a.db, id)
			if err != nil {
				return result, err
			}

			same, err := database.SameContent(r.Context(), a.db, book, existing)
			if err != nil {
				return result, err
			}

			comic.Existing = append(comic.Existing, existingComic{existing, same})
		}

		result = append(result, comic)
	}

	return result, nil
}

// decideImport deletes a new comic, adds it as another version or puts it
// in the place of an existing one. No file is copied.
func (a *API) decideImport(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Action   string `json:"action"`
		Existing string `json:"existing"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil ||
		!slices.Contains([]string{"delete", "add", "replace"}, input.Action) {
		writeError(w, 400, "Invalid decision")
		return
	}

	// Files and database must not change meanwhile.
	_ = database.WithScanLock(func() error {
		imports, err := a.waitingImports(r.Context())
		if err != nil {
			log.Printf("Imports: %v", err)
			writeError(w, 500, "Unable to look for new comics")
			return nil
		}

		index := slices.IndexFunc(imports, func(i organize.Import) bool { return i.Book.ID == r.PathValue("id") })
		if index < 0 {
			writeError(w, 409, "This comic is no longer waiting for a decision")
			return nil
		}

		if input.Action != "add" && !a.resolveImport(w, r, imports[index], input.Existing, input.Action == "replace") {
			return nil
		}

		if input.Action != "delete" {
			if err := organize.Accept(r.Context(), a.db, imports[index]); err != nil {
				log.Printf("Import %q: %v", imports[index].Book.RelativePath, err)
				writeError(w, 500, "The new comic could not be moved. Its file is still in the inbox.")
				return nil
			}
		}

		writeJSON(w, 200, map[string]bool{"ok": true})

		return nil
	})
}

// resolveImport deletes the file of the import or, to replace it, that of
// the existing comic. The other file must really be there.
func (a *API) resolveImport(w http.ResponseWriter, r *http.Request, i organize.Import, existingID string, replace bool) bool {
	if !slices.Contains(i.Existing, existingID) {
		writeError(w, 409, "The existing comic has changed. Load the page again.")
		return false
	}

	existing, ok := a.findBook(w, r, existingID)
	if !ok {
		return false
	}

	gone, kept := i.Book.BookRecord, existing
	if replace {
		gone, kept = kept, gone
	}

	if err := librarysecurity.ValidateArchiveSource(kept.Path, kept.Modified, kept.Size); err != nil {
		log.Printf("Import %q: %v", i.Book.RelativePath, err)
		writeError(w, 409, "The file to keep has changed. Scan the library.")
		return false
	}

	return a.deleteFile(w, r, gone, kept)
}
