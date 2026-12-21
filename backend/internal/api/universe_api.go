package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"unicode/utf8"

	"hermes/internal/database"
)

// registerUniverseRoutes registers franchise browsing endpoints.
func (a *API) registerUniverseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/realities", a.listRealities)
	mux.HandleFunc("GET /api/realities/{id}/issues", a.listRealityIssues)
	mux.HandleFunc("GET /api/universes/{id}/curated-orders", a.listCuratedOrders)
	mux.HandleFunc("GET /api/catalog/orders/{id}", a.getCuratedOrder)
	mux.HandleFunc("GET /api/universes/{id}/continuities", a.listContinuities)
	mux.HandleFunc("GET /api/continuities/{id}/chronology", a.getChronology)
	mux.HandleFunc("GET /api/continuities/{id}/arcs", a.getChronologyArcs)
	mux.HandleFunc("GET /api/books/{id}/timelines", a.getBookTimelines)
	mux.HandleFunc("GET /api/continuities/{id}/arcs/progress", a.getTimelineArcProgress)
	mux.HandleFunc("POST /api/continuities/{id}/arcs/lookup", a.lookupTimelineArcs)
	mux.HandleFunc("GET /api/chronology/{id}/synopsis", a.getChronologySynopsis)
	mux.HandleFunc("GET /api/chronology/{id}/location", a.getChronologyLocation)
	mux.HandleFunc("GET /api/universes/{id}/reading-orders", a.getAutomaticReadingOrders)
	mux.HandleFunc("POST /api/universes", a.createUniverse)
	mux.HandleFunc("GET /api/books/{id}/universes", a.getBookUniverses)
	mux.HandleFunc("PUT /api/books/{id}/universes", a.setBookUniverses)
	mux.HandleFunc("DELETE /api/books/{id}/universes", a.resetBookUniverses)
	mux.HandleFunc("GET /api/universes", a.listUniverses)
	mux.HandleFunc("GET /api/universes/{id}/books", a.listUniverseBooks)
}

// universeFailure maps database errors to safe public responses.
func universeFailure(
	w http.ResponseWriter,
	operation string,
	err error,
) {
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Universe not found")
		return
	}

	log.Printf("Universe %s: %v", operation, err)
	writeError(w, 500, "Unable to retrieve universe")
}

// listUniverses returns available franchise collections,
// custom universes and the virtual unclassified collection.
func (a *API) listUniverses(
	w http.ResponseWriter,
	r *http.Request,
) {
	result, err := database.ListUniversesForUser(userID(r), a.db)

	if err != nil {
		universeFailure(w, "list", err)
		return
	}

	writeJSON(w, 200, result)
}

// listUniverseBooks returns paginated available books with
// effective membership provenance and current reading progress.
func (a *API) listUniverseBooks(
	w http.ResponseWriter,
	r *http.Request,
) {
	query := r.URL.Query()
	limit := 48
	offset := 0

	if value := query.Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 1 || parsed > 200 {
			writeError(w, 400, "Invalid universe book limit")
			return
		}

		limit = parsed
	}

	if value := query.Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 0 {
			writeError(w, 400, "Invalid universe book offset")
			return
		}

		offset = parsed
	}

	search := query.Get("search")

	if !utf8.ValidString(search) ||
		utf8.RuneCountInString(search) > 500 {
		writeError(w, 400, "Invalid universe search")
		return
	}

	result, err := database.ListUniverseBooksForUser(userID(r),
		a.db,
		r.PathValue("id"),
		search,
		limit,
		offset,
	)

	if err != nil {
		universeFailure(w, "books", err)
		return
	}

	writeJSON(w, 200, result)
}
