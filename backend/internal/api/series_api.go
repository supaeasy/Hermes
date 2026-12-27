package api

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"

	"hermes/internal/database"
)

// listSeries returns paginated series summaries with
// optional library, language and started filtering and title search.
func (a *API) listSeries(
	w http.ResponseWriter,
	r *http.Request,
) {
	query := r.URL.Query()

	limit, _ := strconv.Atoi(query.Get("limit"))
	offset, _ := strconv.Atoi(query.Get("offset"))

	result, err := database.ListSeriesForUser(userID(r),
		a.db,
		query.Get("libraryId"),
		query.Get("search"),
		limit,
		offset,
		query.Get("started") == "1",
		query.Get("language"),
	)

	if err != nil {
		log.Printf("List series: %v", err)
		writeError(w, 500, "Unable to retrieve series")
		return
	}

	writeJSON(w, 200, result)
}

// getSeries returns a series with naturally ordered books,
// reading progress and the next recommended book.
func (a *API) getSeries(
	w http.ResponseWriter,
	r *http.Request,
) {
	result, err := database.GetSeriesDetailForUser(userID(r),
		a.db,
		r.PathValue("id"),
	)

	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, 404, "Series not found")
		return
	}

	if err != nil {
		log.Printf("Get series: %v", err)
		writeError(w, 500, "Unable to retrieve series")
		return
	}

	writeJSON(w, 200, result)
}
