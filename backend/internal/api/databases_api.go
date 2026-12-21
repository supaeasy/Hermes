package api

import (
	"net/http"

	"hermes/internal/downloads"
)

// SetDownloads attaches the manager of optional databases.
// Must be called before the HTTP server starts.
func (a *API) SetDownloads(manager *downloads.Manager) {
	a.downloads = manager
}

// databasesStatus reports installed and available databases.
func (a *API) databasesStatus(w http.ResponseWriter, r *http.Request) {
	if a.downloads == nil {
		writeError(w, 503, "Database downloads are unavailable")
		return
	}

	writeJSON(w, 200, a.downloads.Status(r.Context()))
}

// updateDatabases starts downloading what is missing or outdated.
func (a *API) updateDatabases(w http.ResponseWriter, r *http.Request) {
	if a.downloads == nil {
		writeError(w, 503, "Database downloads are unavailable")
		return
	}

	a.downloads.Update(r.Context())
	a.databasesStatus(w, r)
}
