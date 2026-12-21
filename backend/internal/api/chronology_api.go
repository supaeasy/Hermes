package api

import (
	"net/http"
	"strconv"

	"hermes/internal/database"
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
