package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"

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

	none, err := database.HasNoOriginals(r.Context(), a.db, bookID)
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
		"manual": none || source == database.ManualContents,
		"none":   none,
	})
}

// originalCandidates lists original issues a comic may contain, or those
// that fit ?search=.
func (a *API) originalCandidates(w http.ResponseWriter, r *http.Request) {
	book, ok := a.matchBook(w, r)
	if !ok {
		return
	}

	search := r.URL.Query().Get("search")
	if len(search) > 300 {
		writeError(w, 400, "The search is too long")
		return
	}

	issues, err := a.coverRecognition.OriginalCandidates(r.Context(), book, search)

	var unknown offline.NameError
	if errors.As(err, &unknown) {
		writeError(w, 400, unknown.Error())
		return
	}

	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("Original candidates: %v", err)
		}
		writeError(w, 500, "Unable to search the comic catalog")
		return
	}

	writeJSON(w, 200, issues)
}

// saveOriginals replaces the original issues of a comic with those an
// administrator entered, chose or both, or stores that it contains none.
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
		Text     string  `json:"text"`
		IssueIDs []int64 `json:"issueIds"`
		None     bool    `json:"none"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		writeError(w, 400, "Invalid original issues")
		return
	}

	if input.None {
		marked, err := database.SetNoOriginals(r.Context(), a.db, book.ID)

		switch {
		case err != nil:
			log.Printf("Save original issues: %v", err)
			writeError(w, 500, "Unable to save the original issues")
		case !marked:
			writeError(w, 409, "This comic already has original issues")
		default:
			a.writeOriginals(w, r, book.ID)
		}

		return
	}

	known, err := database.ContainedIssues(r.Context(), a.db, book.ID)
	if err != nil {
		log.Printf("Save original issues: %v", err)
		writeError(w, 500, "Unable to save the original issues")
		return
	}

	var issues []database.CollectedIssue

	if strings.TrimSpace(input.Text) != "" || len(input.IssueIDs) == 0 {
		issues, err = a.offlineProvider.NamedIssues(r.Context(), input.Text, known)
	}

	if err == nil && len(input.IssueIDs) > 0 {
		named := make(map[string]bool, len(issues))
		for _, issue := range issues {
			named[offline.NameIssue(issue.Comic)] = true
		}

		var chosen []offline.OriginalGuess
		chosen, err = a.offlineProvider.CatalogOriginals(r.Context(), input.IssueIDs)

		if err == nil && len(chosen) != len(input.IssueIDs) {
			writeError(w, 400, "The catalog does not list all chosen issues")
			return
		}

		for _, issue := range chosen {
			if !named[offline.NameIssue(issue.Comic)] {
				issues = append(issues, database.CollectedIssue{Comic: issue.Comic})
			}
		}
	}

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
