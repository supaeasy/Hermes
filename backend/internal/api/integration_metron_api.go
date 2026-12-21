package api

import (
	"context"
	"net/http"
	"time"

	"hermes/internal/database"
	"hermes/internal/omnibus"
)

type metronIntegrationStatus struct {
	CredentialEntryAllowed bool   `json:"credentialEntryAllowed"`
	Enabled                bool   `json:"enabled"`
	Configured             bool   `json:"configured"`
	ArtworkEnabled         bool   `json:"artworkEnabled"`
	CredentialSource       string `json:"credentialSource"`
	CachedCollections      int    `json:"cachedCollections"`
	CachedReferences       int    `json:"cachedReferences"`
	Website                string `json:"website"`

	// Available is false without cover recognition, which knows the
	// original issues to ask for.
	Available bool   `json:"available"`
	Error     string `json:"error"`
	database.MetronStats
}

// MetronProvider returns the configured access for background requests.
func (a *API) MetronProvider(ctx context.Context) (*omnibus.MetronHashProvider, error) {
	return a.metronRuntime.provider(ctx, a.db)
}

func (a *API) metronIntegration(
	w http.ResponseWriter,
	r *http.Request,
) {
	if identity(r).Role != "admin" {
		writeError(w, 403, "Administrator required")
		return
	}

	configuration, configured, err :=
		a.metronRuntime.snapshot(r.Context(), a.db)

	if err != nil {
		writeError(w, 503, "Integration configuration unavailable")
		return
	}

	result := metronIntegrationStatus{
		CredentialEntryAllowed: metronCredentialTransportAllowed(r),
		Enabled:                configuration.Enabled,
		Configured:             configured,
		ArtworkEnabled:         configuration.ArtworkEnabled,
		CredentialSource:       configuration.CredentialSource,
		Website:                "https://metron.cloud/",
	}

	err = a.db.QueryRowContext(r.Context(), `
        SELECT COUNT(*),
            COALESCE(SUM(
                CASE WHEN json_valid(reference_json)
                THEN json_array_length(reference_json)
                ELSE 0 END
            ), 0)
        FROM omnibus_artwork_cache
    `).Scan(
		&result.CachedCollections,
		&result.CachedReferences,
	)

	if err != nil {
		writeError(w, 503, "Integration statistics unavailable")
		return
	}

	if result.MetronStats, err = database.GetMetronStats(r.Context(), a.db); err != nil {
		writeError(w, 503, "Integration statistics unavailable")
		return
	}

	if a.coverRecognition != nil {
		result.Available = true
		result.Error = a.coverRecognition.MetronError()
	}

	writeJSON(w, 200, result)
}

func (a *API) testMetronIntegration(
	w http.ResponseWriter,
	r *http.Request,
) {
	if identity(r).Role != "admin" {
		writeError(w, 403, "Administrator required")
		return
	}

	select {
	case artworkResolutionGate <- struct{}{}:
		defer func() { <-artworkResolutionGate }()
	default:
		writeError(w, 409, "Another Metron request is active")
		return
	}

	provider, err := a.metronRuntime.provider(r.Context(), a.db)

	if err != nil {
		writeError(w, 409, "Metron is disabled or not configured")
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 20*time.Second,
	)

	defer cancel()

	started := time.Now()

	if err := provider.TestConnectivity(ctx); err != nil {
		writeError(w, 502, "Connection failed. Check credentials and network access.")
		return
	}

	writeJSON(w, 200, map[string]any{
		"status":    "connected",
		"latencyMs": time.Since(started).Milliseconds(),
	})
}
