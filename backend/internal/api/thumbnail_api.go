package api

import (
	"database/sql"
	"errors"
	"hermes/internal/database"
	"log"
	"net/http"

	"hermes/internal/archive"
	"hermes/internal/coverqueue"
	"hermes/internal/thumbnail"
)

// serveThumbnail delivers existing cached JPEG artwork.
//
// Missing covers return a non-cacheable response so the
// frontend can request prioritized background generation.
//
// Image requests never decode source archives or wait
// for active cover generation.
func (a *API) serveThumbnail(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Prevent browsers from caching temporary error responses.
	w.Header().Set("Cache-Control", "no-store")

	book, ok := a.findBook(w, r, r.PathValue("id"))
	if !ok {
		return
	}

	if !archive.IsSupported(book.Format) {
		writeError(w, 501, "Cover format not supported yet")
		return
	}

	// Apply the same authorization rules as the cover queue.
	if err := coverqueue.AuthorizeBookCover(a.db, book); err != nil {
		writeError(w, 403, "Cover source unavailable or unauthorized")
		return
	}

	destination := thumbnail.CoverPath(
		book.ID,
		book.Modified,
		book.Size,
	)

	// Manual artwork takes priority over generated covers.
	// Original artwork remains accessible to the editor.
	if r.URL.Query().Get("original") != "1" {
		artwork, err := database.GetBookArtwork(a.db, book.ID)

		if err == nil {
			customPath, pathErr := thumbnail.CustomArtworkPath(
				artwork.ArtworkKey,
			)

			if pathErr == nil && thumbnail.CoverExists(customPath) {
				destination = customPath
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			log.Printf("Get custom artwork: %v", err)
			writeError(w, 500, "Unable to retrieve artwork")
			return
		}
	}

	// Missing artwork is handled by the cover status endpoint.
	if !thumbnail.CoverExists(destination) {
		w.Header().Set("X-Hermes-Cache", "MISS")
		writeError(w, 404, "Cover not generated yet")
		return
	}

	// Only successfully generated artwork receives cache headers.
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Hermes-Cache", "HIT")

	http.ServeFile(w, r, destination)
}
