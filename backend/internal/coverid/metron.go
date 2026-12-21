package coverid

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"slices"
	"strings"
	"time"

	"hermes/internal/database"
	"hermes/internal/omnibus"
)

const (
	// One issue takes up to three requests. Metron allows 20 per
	// minute, and testing the connection must stay possible.
	metronInterval = 10 * time.Second
	metronIdle     = time.Minute
	metronRetry    = 5 * time.Minute
)

// MetronSource returns the configured Metron access, or an error while
// the integration is disabled.
type MetronSource func(context.Context) (*omnibus.MetronHashProvider, error)

// RunMetron asks Metron once for every original issue in the library
// to fill what the comic catalog lacks, such as teams and story arcs.
func (w *Worker) RunMetron(ctx context.Context, source MetronSource) {
	for ctx.Err() == nil {
		wait := metronIdle

		if metron, err := source(ctx); err == nil {
			err := w.metronNext(ctx, metron)

			switch {
			case err == nil:
				wait = metronInterval
				w.setMetronError("")
			case errors.Is(err, sql.ErrNoRows):
				w.setMetronError("")
			case ctx.Err() == nil:
				wait = metronRetry
				w.setMetronError(err.Error())
				log.Printf("Metron: %v", err)
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// metronNext asks for one issue; sql.ErrNoRows means none is left.
func (w *Worker) metronNext(ctx context.Context, metron *omnibus.MetronHashProvider) error {
	id, err := database.NextMetronIssue(ctx, w.db)
	if err != nil {
		return err
	}

	series, startYear, number, err := w.provider.IssueIdentity(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return database.SaveMetronIssue(ctx, w.db, id, nil)
	}

	if err != nil {
		return err
	}

	issue, err := metron.LookupIssue(ctx, id, series, startYear, number)
	if err != nil {
		return err
	}

	if issue == nil {
		return database.SaveMetronIssue(ctx, w.db, id, nil)
	}

	return database.SaveMetronIssue(ctx, w.db, id, metronDetails(issue))
}

func metronDetails(issue *omnibus.MetronIssue) *database.BookMetadata {
	creators := func(roles ...string) string {
		var names []string

		for _, role := range roles {
			for _, name := range issue.Credits[role] {
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}

		return strings.Join(names, ", ")
	}

	return &database.BookMetadata{
		Writer:      creators("writer", "story", "script", "plot"),
		Penciller:   creators("penciller", "artist"),
		Inker:       creators("inker", "artist"),
		Colorist:    creators("colorist"),
		Letterer:    creators("letterer"),
		CoverArtist: creators("cover"),
		Editor:      creators("editor", "senior editor", "group editor"),
		Characters:  strings.Join(issue.Characters, ", "),
		Teams:       strings.Join(issue.Teams, ", "),
		StoryArc:    strings.Join(issue.StoryArcs, ", "),
		Summary:     issue.Summary,
		AgeRating:   issue.Rating,
	}
}

func (w *Worker) setMetronError(message string) {
	w.metronMu.Lock()
	defer w.metronMu.Unlock()

	w.metronError = message
}

// MetronError describes why the last request failed, if it did.
func (w *Worker) MetronError() string {
	w.metronMu.Lock()
	defer w.metronMu.Unlock()

	return w.metronError
}
