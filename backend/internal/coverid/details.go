package coverid

import (
	"context"
	"database/sql"
	"errors"

	"hermes/internal/activity"
	"hermes/internal/database"
)

// Raise detailsAlgorithm to describe all comics again.
const detailsAlgorithm = "3"

// describe adds credits, characters and summaries from the catalog
// to all identified comics. It needs no requests and takes seconds.
func (w *Worker) describe(ctx context.Context) error {
	version := detailsAlgorithm + ":" + w.provider.Version

	for w.provider.HasDetails() && ctx.Err() == nil && !activity.Reader.Busy() {
		book, issueID, err := database.NextBookForDetails(ctx, w.db, version)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}

		if err != nil {
			return err
		}

		originals, err := database.ContainedIssues(ctx, w.db, book.ID)
		if err != nil {
			return err
		}

		ids, err := w.provider.EnglishIssues(ctx, issueID, originals)
		if err != nil {
			return err
		}

		if err := database.QueueMetronIssues(ctx, w.db, book.ID, ids); err != nil {
			return err
		}

		extra, err := database.MetronIssues(ctx, w.db, ids)
		if err != nil {
			return err
		}

		details, err := w.provider.Details(ctx, issueID, originals, extra)
		if err != nil {
			return err
		}

		// Names such as "15 (Panini 2013)" fill gaps in the catalog.
		if q, _ := parseName(book.RelativePath); details.Year == nil && issueID > 0 && q.year > 0 {
			details.Year = &q.year
		}

		// Unidentified comics have no language from the catalog. A
		// collection of original issues without a German hint is English.
		if _, details.Language = edition(cleanName(book.RelativePath)); details.Language == "" && len(originals) > 0 {
			details.Language = "en"
		}

		if details.Language == "" {
			if details.Language, err = database.FolderLanguage(ctx, w.db, book); err != nil {
				return err
			}
		}

		if err := database.SaveBookDetails(ctx, w.db, book, version, details); err != nil {
			return err
		}
	}

	return ctx.Err()
}
