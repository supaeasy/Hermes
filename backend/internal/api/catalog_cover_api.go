package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"

	"hermes/internal/coverid"
	"hermes/internal/database"
	"hermes/internal/offline"
)

// catalogCover serves the published cover of a catalog issue, for
// issues that are missing or only inside a collection.
func (a *API) catalogCover(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, 400, "Invalid catalog issue")
		return
	}

	var data []byte

	// Covers loaded before cost no request and are always shown.
	if r.URL.Query().Get("cached") == "1" {
		data, err = coverid.CachedCatalogCover(id)
	} else if identity(r).Role != "admin" {
		// New covers use the owner's limited GCD requests.
		writeError(w, 403, "Administrator required")
		return
	} else if a.coverRecognition == nil {
		writeError(w, 409, "Cover recognition is not enabled")
		return
	} else {
		data, err = a.coverRecognition.CatalogCover(r.Context(), id)
	}

	var limit coverid.LimitError

	switch {
	case errors.Is(err, coverid.ErrNotCached):
		writeError(w, 404, "Cover not loaded yet")
		return
	case errors.As(err, &limit):
		w.Header().Set("Retry-After", strconv.Itoa(int(limit.Wait.Seconds())+1))
		writeError(w, 429, limit.Error())
		return
	case errors.Is(err, coverid.ErrNoCover):
		writeError(w, 404, "No published cover")
		return
	case err != nil:
		if r.Context().Err() == nil {
			log.Printf("Catalog cover %d: %v", id, err)
		}
		writeError(w, 502, "Cover unavailable")
		return
	}

	w.Header().Set("Content-Type", http.DetectContentType(data))
	w.Header().Set("Cache-Control", "private, max-age=604800")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(data)
}

// addCatalogIssues names the catalog issue of each chronology entry
// where it is certain, so its cover can be shown.
func (a *API) addCatalogIssues(r *http.Request, nodes []database.ChronologyNode) {
	if a.offlineProvider == nil {
		return
	}

	for i := range nodes {
		node := &nodes[i]
		node.CatalogIssueID = offline.IssueReference(node.SourceReference)

		if node.CatalogIssueID != 0 || node.SeriesStartYear == nil {
			continue
		}

		id, err := a.offlineProvider.IssueByTitle(
			r.Context(), node.SeriesName, *node.SeriesStartYear, node.IssueNumber,
		)
		if err != nil {
			log.Printf("Catalog issue of %q: %v", node.Title, err)
			return
		}

		node.CatalogIssueID = id
	}
}

// missingIssues lists the catalog issues of a series that are not in
// the library, judged by their numbers.
func (a *API) missingIssues(w http.ResponseWriter, r *http.Request) {
	if a.offlineProvider == nil {
		writeError(w, 409, "The comic catalog is not installed")
		return
	}

	issue, numbers, identified, err := database.SeriesCatalogIssues(r.Context(), a.db, r.PathValue("id"))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Series not identified")
		return
	}

	if err != nil {
		log.Printf("Missing issues: %v", err)
		writeError(w, 500, "Unable to list missing issues")
		return
	}

	series, issues, err := a.offlineProvider.SeriesIssues(r.Context(), issue)
	if err != nil {
		log.Printf("Missing issues: %v", err)
		writeError(w, 500, "Unable to list missing issues")
		return
	}

	// Issues inside collections are in the library, too.
	collected, err := database.CollectedNumbers(r.Context(), a.db, series.Name, series.StartYear)
	if err != nil {
		log.Printf("Missing issues: %v", err)
		writeError(w, 500, "Unable to list missing issues")
		return
	}

	missing := make([]offline.CatalogIssue, 0)
	for _, item := range issues {
		number := database.NormalizeIssueNumber(item.Number)

		if !identified[item.ID] && !numbers[number] && !collected[number] {
			missing = append(missing, item)
		}
	}

	writeJSON(w, 200, map[string]any{
		"series":  series,
		"total":   len(issues),
		"missing": missing,
	})
}
