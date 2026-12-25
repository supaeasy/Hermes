package api

import (
	"log"
	"net/http"

	"hermes/internal/database"
)

// setFavourite marks a book as a favourite of the signed-in account with
// PUT and removes the mark with DELETE.
func (a *API) setFavourite(w http.ResponseWriter, r *http.Request) {
	book, ok := a.findBook(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	if err := database.SetFavouriteForUser(userID(r), a.db, book.ID, r.Method == http.MethodPut); err != nil {
		log.Printf("Save favourite: %v", err)
		writeError(w, 500, "Unable to save the favourite")
		return
	}

	writeJSON(w, 200, map[string]bool{"ok": true})
}
