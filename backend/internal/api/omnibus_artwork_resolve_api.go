package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"hermes/internal/database"
	"hermes/internal/librarysecurity"
	"hermes/internal/omnibus"
)

var artworkResolutionGate = make(chan struct{}, 1)

func (a *API) cachedCollectionArtwork(
	ctx context.Context,
	bookID string,
	source artworkCollectionSource,
) ([]omnibus.MetronSeriesReference, error) {
	data, err := database.LoadOmnibusArtworkCache(
		ctx, a.db, bookID, source.Fingerprint,
	)

	if err != nil {
		return nil, err
	}

	var refs []omnibus.MetronSeriesReference

	if err := json.Unmarshal(data, &refs); err != nil {
		return nil, err
	}

	if err := omnibus.ValidateCollectionArtwork(
		source.References, refs,
	); err != nil {
		return nil, err
	}

	return refs, nil
}

func (a *API) omnibusArtworkCatalog(
	w http.ResponseWriter,
	r *http.Request,
) {
	if identity(r).Role != "admin" {
		writeError(w, 403, "Administrator required")
		return
	}

	book, ok := a.findBook(w, r, r.PathValue("id"))

	if !ok {
		return
	}

	var kind string

	if a.db.QueryRowContext(r.Context(), `
        SELECT l.type
        FROM libraries l
        JOIN books b ON b.library_id=l.id
        WHERE b.id=?
    `, book.ID).Scan(&kind) != nil || (kind != "comics" && kind != "mixed") {
		writeError(w, 400, "Comic library required")
		return
	}

	authorized, err := librarysecurity.AuthorizeArchive(
		a.db, book,
	)

	if err != nil ||
		librarysecurity.ValidateArchiveSource(
			authorized.Path, book.Modified, book.Size,
		) != nil {
		writeError(w, 409, "Archive source unavailable")
		return
	}

	source, err := a.readArtworkCollection(
		r.Context(), book,
	)

	if err != nil {
		writeJSON(w, 200, map[string]any{
			"status": "collection_unavailable",
		})

		return
	}

	refs, err := a.cachedCollectionArtwork(
		r.Context(), book.ID, source,
	)

	if err == nil {
		writeJSON(w, 200, map[string]any{
			"status":         "ready",
			"cached":         true,
			"source":         "metron",
			"referenceCount": len(refs),
		})

		return
	}

	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{
			"status":             "not_resolved",
			"expectedReferences": len(source.References),
		})

		return
	}

	if !a.runtimeArtworkEnabled() {
		writeError(w, 409, "Artwork recognition disabled")
		return
	}

	select {
	case artworkResolutionGate <- struct{}{}:
		defer func() { <-artworkResolutionGate }()
	default:
		writeError(w, 409, "Another artwork resolution is active")
		return
	}

	// A previous request may have populated the cache.
	refs, err = a.cachedCollectionArtwork(
		r.Context(), book.ID, source,
	)

	if err == nil {
		writeJSON(w, 200, map[string]any{
			"status":         "ready",
			"cached":         true,
			"source":         "metron",
			"referenceCount": len(refs),
		})

		return
	}

	if !a.runtimeArtworkEnabled() {
		writeError(w, 409, "Artwork recognition disabled")
		return
	}

	provider, err := a.metronRuntime.provider(
		r.Context(), a.db,
	)

	if err != nil {
		writeError(w, 503, "Metron provider unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 90*time.Second,
	)

	defer cancel()

	refs, err = provider.ResolveCollectionArtwork(
		ctx, source.References,
	)

	if err != nil {
		writeError(w, 502, "Unable to resolve complete artwork references")
		return
	}

	if err := omnibus.ValidateCollectionArtwork(
		source.References, refs,
	); err != nil {
		writeError(w, 502, "Artwork reference validation failed")
		return
	}

	current, err := database.GetBook(a.db, book.ID)

	if err != nil ||
		current.Modified != book.Modified ||
		current.Size != book.Size ||
		current.Path != book.Path {
		writeError(w, 409, "Archive changed during resolution")
		return
	}

	currentSource, err := a.readArtworkCollection(ctx, current)

	if err != nil ||
		currentSource.Fingerprint != source.Fingerprint {
		writeError(w, 409, "Collection changed during resolution")
		return
	}

	currentArchive, err := librarysecurity.AuthorizeArchive(
		a.db, current,
	)

	if err != nil ||
		currentArchive.Path != authorized.Path ||
		librarysecurity.ValidateArchiveSource(
			currentArchive.Path,
			current.Modified,
			current.Size,
		) != nil {
		writeError(w, 409, "Archive source changed")
		return
	}

	encoded, err := json.Marshal(refs)

	if err != nil {
		writeError(w, 500, "Reference serialization failed")
		return
	}

	if err := database.SaveOmnibusArtworkCache(
		ctx,
		a.db,
		book.ID,
		source.Fingerprint,
		encoded,
	); err != nil {
		writeError(w, 503, "Reference persistence failed")
		return
	}

	writeJSON(w, 200, map[string]any{
		"status":         "ready",
		"cached":         false,
		"source":         "metron",
		"referenceCount": len(refs),
	})
}
