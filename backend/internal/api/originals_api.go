package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// getOriginals lists the original issues inside a comic, each written
// as it can be entered.
func (a *API) getOriginals(w http.ResponseWriter, r *http.Request) {
	if book, ok := a.findBook(w, r, r.PathValue("id")); ok {
		a.writeOriginals(w, r, book.ID)
	}
}

func (a *API) writeOriginals(w http.ResponseWriter, r *http.Request, bookID string) {
	source, err := database.ContentsSource(r.Context(), a.db, bookID)
	if err != nil {
		log.Printf("Original issues: %v", err)
		writeError(w, 500, "Unable to load the original issues")
		return
	}

	issues, err := database.ContainedIssues(r.Context(), a.db, bookID)
	if err != nil {
		log.Printf("Original issues: %v", err)
		writeError(w, 500, "Unable to load the original issues")
		return
	}

	names := make([]string, len(issues))
	for i, issue := range issues {
		names[i] = offline.NameIssue(issue)
	}

	writeJSON(w, 200, map[string]any{
		"issues": names,
		"source": source,
		"manual": source == database.ManualContents,
	})
}

// saveOriginals replaces the original issues of a comic with those an
// administrator entered.
func (a *API) saveOriginals(w http.ResponseWriter, r *http.Request) {
	book, ok := a.findBook(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	if a.offlineProvider == nil {
		writeError(w, 409, "The comic catalog is not installed")
		return
	}

	var input struct {
		Text string `json:"text"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		writeError(w, 400, "Invalid original issues")
		return
	}

	known, err := database.ContainedIssues(r.Context(), a.db, book.ID)
	if err != nil {
		log.Printf("Save original issues: %v", err)
		writeError(w, 500, "Unable to save the original issues")
		return
	}

	issues, err := a.offlineProvider.NamedIssues(r.Context(), input.Text, known)

	var unknown offline.NameError
	if errors.As(err, &unknown) {
		writeError(w, 400, unknown.Error())
		return
	}

	if err == nil {
		err = database.SaveCollectedEdition(a.db, database.CollectedEdition{
			BookID: book.ID, Source: database.ManualContents, Reference: "file:" + book.RelativePath,
			SourceModified: book.Modified, SourceSize: book.Size, Issues: issues,
		})
	}

	// Writers, artists and characters come from the originals.
	if err == nil {
		err = database.ForgetBookDetails(r.Context(), a.db, book.ID)
	}

	if err != nil {
		log.Printf("Save original issues: %v", err)
		writeError(w, 500, "Unable to save the original issues")
		return
	}

	a.writeOriginals(w, r, book.ID)
}

// resetOriginals removes the issues entered by hand and lets the
// comic be read again.
func (a *API) resetOriginals(w http.ResponseWriter, r *http.Request) {
	book, ok := a.findBook(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	if err := database.RestoreAutomaticContents(r.Context(), a.db, book.ID); err != nil {
		log.Printf("Reset original issues: %v", err)
		writeError(w, 500, "Unable to save the original issues")
		return
	}

	a.writeOriginals(w, r, book.ID)
}
