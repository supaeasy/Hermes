package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"

	"hermes/internal/coverid"
	"hermes/internal/database"
)

// matchBook returns the comic an administrator wants to identify.
func (a *API) matchBook(w http.ResponseWriter, r *http.Request) (database.BookRecord, bool) {
	if identity(r).Role != "admin" {
		writeError(w, 403, "Administrator required")
		return database.BookRecord{}, false
	}

	if a.coverRecognition == nil {
		writeError(w, 409, "Cover recognition is not enabled")
		return database.BookRecord{}, false
	}

	return a.findBook(w, r, r.PathValue("id"))
}

// matchCandidates lists catalog issues that could be the comic, judged
// by its name or by ?search=.
func (a *API) matchCandidates(w http.ResponseWriter, r *http.Request) {
	book, ok := a.matchBook(w, r)
	if !ok {
		return
	}

	search := r.URL.Query().Get("search")
	if len(search) > 300 {
		writeError(w, 400, "The search is too long")
		return
	}

	choices, err := a.coverRecognition.Choices(r.Context(), book, search)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("Match candidates: %v", err)
		}
		writeError(w, 500, "Unable to search the comic catalog")
		return
	}

	writeJSON(w, 200, choices)
}

// matchSimilarity compares the comic with a published cover that the
// page has just loaded.
func (a *API) matchSimilarity(w http.ResponseWriter, r *http.Request) {
	book, ok := a.matchBook(w, r)
	if !ok {
		return
	}

	issue, err := strconv.ParseInt(r.PathValue("issue"), 10, 64)
	if err != nil || issue <= 0 {
		writeError(w, 400, "Invalid catalog issue")
		return
	}

	similarity, err := coverid.Similarity(book, issue)

	switch {
	case errors.Is(err, coverid.ErrNotCached), errors.Is(err, coverid.ErrNoCover), errors.Is(err, os.ErrNotExist):
		writeError(w, 404, "Cover unavailable")
	case err != nil:
		log.Printf("Cover similarity: %v", err)
		writeError(w, 500, "Unable to compare the covers")
	default:
		writeJSON(w, 200, map[string]string{"similarity": similarity})
	}
}

// saveMatch identifies the comic as the chosen catalog issue or, without
// one, puts it into the series that was entered.
func (a *API) saveMatch(w http.ResponseWriter, r *http.Request) {
	book, ok := a.matchBook(w, r)
	if !ok {
		return
	}

	var input struct {
		IssueID   int64  `json:"issueId"`
		Series    string `json:"series"`
		Number    string `json:"number"`
		Publisher string `json:"publisher"`
		StartYear *int   `json:"startYear"`
	}

	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || input.IssueID < 0 {
		writeError(w, 400, "Invalid catalog issue")
		return
	}

	var err error

	if input.IssueID > 0 {
		err = a.coverRecognition.Assign(r.Context(), book, input.IssueID)
	} else {
		series := strings.Join(strings.Fields(input.Series), " ")
		number := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input.Number), "#"))
		publisher := strings.Join(strings.Fields(input.Publisher), " ")

		switch {
		case series == "":
			writeError(w, 400, "Enter a series")
			return
		case len(series) > 200 || len(number) > 20 || len(publisher) > 200:
			writeError(w, 400, "The entry is too long")
			return
		case input.StartYear != nil && (*input.StartYear < 1800 || *input.StartYear > 2199):
			writeError(w, 400, "Invalid start year")
			return
		}

		err = a.coverRecognition.AssignOwn(r.Context(), book, series, number, publisher, input.StartYear)
	}

	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Issue not found in the catalog")
		return
	}

	if err != nil {
		log.Printf("Assign issue: %v", err)
		writeError(w, 500, "Unable to assign the issue")
		return
	}

	writeJSON(w, 200, map[string]bool{"ok": true})
}
