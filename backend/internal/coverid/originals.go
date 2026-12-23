package coverid

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strings"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// "Nightwing (2011) 22-23", with the numbers at the end.
var trailingNumbers = regexp.MustCompile(`^(.+?)\s+(\d[\d.]*(\s*[-–,;&+]\s*\d[\d.]*)*)$`)

// OriginalCandidates lists original issues a translated comic may
// contain or, with a search, those that fit it. An issue or a range that
// is named exactly comes back as suggested. It sends no requests.
func (w *Worker) OriginalCandidates(
	ctx context.Context,
	book database.BookRecord,
	search string,
) ([]offline.OriginalGuess, error) {
	search = strings.TrimSpace(search)

	if search == "" {
		match, err := database.GetCoverMatch(w.db, book)
		if errors.Is(err, sql.ErrNoRows) {
			// A collection that the catalog does not list.
			return []offline.OriginalGuess{}, nil
		}

		if err != nil {
			return nil, err
		}

		neighbours, err := database.NeighbourContents(ctx, w.db, book.ID)
		if err != nil {
			return nil, err
		}

		return w.provider.GuessOriginals(ctx, match, neighbours)
	}

	line, several := search, false

	if numbers := trailingNumbers.FindStringSubmatch(strings.ReplaceAll(search, "#", "")); numbers != nil {
		line, several = numbers[1]+" #"+numbers[2], numbers[3] != ""
	}

	var ids []int64

	named, err := w.provider.NamedIssues(ctx, line, nil)
	for _, issue := range named {
		ids = append(ids, issue.CatalogID)
	}

	var unknown offline.NameError
	exact := err == nil

	if errors.As(err, &unknown) && !several {
		choices, err := w.Choices(ctx, book, search)
		if err != nil {
			return nil, err
		}

		for _, choice := range choices {
			ids = append(ids, choice.IssueID)
		}
	} else if err != nil {
		return nil, err
	}

	result, err := w.provider.CatalogOriginals(ctx, ids)
	if err != nil {
		return nil, err
	}

	if exact {
		for i := range result {
			result[i].Suggested = true
		}

		return result, nil
	}

	// Collected editions are no originals.
	result = slices.DeleteFunc(result, func(issue offline.OriginalGuess) bool { return issue.Collected })
	if len(result) == 0 {
		return nil, unknown
	}

	return result, nil
}
