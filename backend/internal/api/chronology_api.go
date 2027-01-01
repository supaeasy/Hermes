package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// listContinuities returns fictional continuity identities
// and documented chronology coverage for a universe.
func (a *API) listContinuities(
	w http.ResponseWriter,
	r *http.Request,
) {
	result, err := database.ListUniverseContinuities(
		a.db, r.PathValue("id"),
	)

	if err != nil {
		universeFailure(w, "continuities", err)
		return
	}

	writeJSON(w, 200, result)
}

// getChronology returns bounded fictional timeline data.
func (a *API) getChronology(
	w http.ResponseWriter,
	r *http.Request,
) {
	query := r.URL.Query()
	limit := 100
	offset := 0

	if value := query.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 1 || parsed > 500 {
			writeError(w, 400, "Invalid chronology limit")
			return
		}

		limit = parsed
	}

	if value := query.Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 0 {
			writeError(w, 400, "Invalid chronology offset")
			return
		}

		offset = parsed
	}

	anchor := query.Get("anchor")

	if len(anchor) > 200 {
		writeError(w, 400, "Invalid chronology anchor")
		return
	}

	if anchor != "" && query.Has("offset") {
		writeError(w, 400, "Anchor and offset are mutually exclusive")
		return
	}

	mode := query.Get("mode")

	switch mode {
	case "", "all", "chronology", "sequence", "collection":
	default:
		writeError(w, 400, "Invalid chronology mode")
		return
	}

	if anchor != "" && mode != "" && mode != "all" {
		writeError(w, 400, "Filtered anchors are unsupported")
		return
	}

	result, err := database.GetChronologyByModeForUser(userID(r),
		a.db, r.PathValue("id"), limit, offset, anchor, mode,
	)

	if err != nil {
		universeFailure(w, "chronology", err)
		return
	}

	// The line map needs no covers and skips the catalog lookups.
	if query.Get("covers") != "0" {
		a.addCatalogIssues(r, result.Nodes)
	}

	writeJSON(w, 200, result)
}

// getAutomaticReadingOrders returns locally generated
// series and embedded metadata reading plans.
//
// These plans do not establish fictional chronology.
func (a *API) getAutomaticReadingOrders(
	w http.ResponseWriter,
	r *http.Request,
) {
	id := r.PathValue("id")

	if _, err := database.ListUniverseContinuities(
		a.db, id,
	); err != nil {
		universeFailure(w, "reading orders", err)
		return
	}

	events, err := database.DiscoverAutomaticReadingOrdersForUser(userID(r),
		a.db, id,
	)

	if err != nil {
		universeFailure(w, "event reading orders", err)
		return
	}

	series, err := database.DiscoverAutomaticSeriesOrdersForUser(userID(r),
		a.db, id,
	)

	if err != nil {
		universeFailure(w, "series reading orders", err)
		return
	}

	writeJSON(w, 200, struct {
		Events []database.AutomaticReadingOrder `json:"events"`
		Series []database.AutomaticReadingOrder `json:"series"`
	}{
		Events: events,
		Series: series,
	})
}

// getChronologyArcs returns the story arcs that link entries of a
// continuity, in the order of each arc.
func (a *API) getChronologyArcs(w http.ResponseWriter, r *http.Request) {
	arcs, err := database.ListChronologyArcs(r.Context(), a.db, r.PathValue("id"))
	if err != nil {
		universeFailure(w, "story arcs", err)
		return
	}

	writeJSON(w, 200, arcs)
}

// getStoryArc returns all issues of the story arc ?name= with the comics
// of the library that hold them.
func (a *API) getStoryArc(w http.ResponseWriter, r *http.Request) {
	arc, err := database.GetStoryArcForUser(r.Context(), userID(r), a.db, r.URL.Query().Get("name"))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Unknown story arc")
		return
	}

	if err != nil {
		log.Printf("Story arc: %v", err)
		writeError(w, 500, "Unable to load the story arc")
		return
	}

	// Comics of the library show their own cover.
	for i := range arc.Issues {
		issue := &arc.Issues[i]
		if len(issue.Books) > 0 || a.offlineProvider == nil {
			continue
		}

		id, err := a.offlineProvider.IssueByTitle(r.Context(), issue.Series, issue.StartYear, issue.Number)
		if err != nil {
			if r.Context().Err() == nil {
				log.Printf("Catalog issue of %q: %v", arc.Name, err)
			}
			break
		}

		issue.CatalogIssueID = id
	}

	writeJSON(w, 200, arc)
}

// getBookTimelines returns where a comic stands in each continuity.
func (a *API) getBookTimelines(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.findBook(w, r, r.PathValue("id")); !ok {
		return
	}

	timelines, err := database.ListBookTimelines(r.Context(), a.db, r.PathValue("id"))
	if err != nil {
		universeFailure(w, "timelines", err)
		return
	}

	writeJSON(w, 200, timelines)
}

// getTimelineArcProgress reports how many issues of a timeline Metron
// has checked for story arcs.
func (a *API) getTimelineArcProgress(w http.ResponseWriter, r *http.Request) {
	progress, err := database.GetTimelineProgress(r.Context(), a.db, r.PathValue("id"))
	if err != nil {
		universeFailure(w, "story arc progress", err)
		return
	}

	writeJSON(w, 200, progress)
}

// lookupTimelineArcs asks Metron for the story arcs of every issue of
// a timeline, not only of the issues in the library.
func (a *API) lookupTimelineArcs(w http.ResponseWriter, r *http.Request) {
	if a.offlineProvider == nil {
		writeError(w, 409, "The comic catalog is not installed")
		return
	}

	nodes, err := database.ContinuityIssues(r.Context(), a.db, r.PathValue("id"))
	if err != nil {
		universeFailure(w, "story arc lookup", err)
		return
	}

	var issues []database.TimelineIssue

	for _, node := range nodes {
		if node.SeriesStartYear == nil {
			continue
		}

		id := offline.IssueReference(node.SourceReference)
		if id == 0 {
			if id, err = a.offlineProvider.IssueByTitle(
				r.Context(), node.SeriesName, *node.SeriesStartYear, node.IssueNumber,
			); err != nil {
				universeFailure(w, "story arc lookup", err)
				return
			}
		}

		if id != 0 {
			issues = append(issues, database.TimelineIssue{
				ID: id, Series: node.SeriesName, StartYear: *node.SeriesStartYear, Number: node.IssueNumber,
			})
		}
	}

	added, err := database.QueueTimelineIssues(r.Context(), a.db, r.PathValue("id"), issues)
	if err != nil {
		universeFailure(w, "story arc lookup", err)
		return
	}

	writeJSON(w, 200, map[string]int{"entries": len(nodes), "issues": len(issues), "queued": added})
}
