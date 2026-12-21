package coverid

import (
	"context"
	"log"
	"slices"
	"strconv"

	"hermes/internal/database"
	"hermes/internal/offline"
)

// maxNeighbour limits how far apart the numbers of neighbours are.
const maxNeighbour = 3

// onlyByName accepts an issue without a published cover if it is the
// only one with exactly this title and year.
func (q query) onlyByName(candidates []offline.CoverCandidate) *offline.CoverCandidate {
	var result *offline.CoverCandidate

	for i := range candidates {
		c := &candidates[i]

		if c.ExtraTokens != 0 || q.year == 0 || issueYear(c.Date) != q.year {
			continue
		}

		if result != nil {
			return nil
		}

		result = c
	}

	return result
}

// inferNeighbours identifies comics whose cover differs from the
// published ones, such as other editions of the same issue. The
// issues next to them in the folder must all belong to one series.
func (w *Worker) inferNeighbours(ctx context.Context) error {
	books, err := database.BooksWithoutCoverMatch(ctx, w.db, w.version)
	if err != nil {
		return err
	}

	for _, book := range books {
		match, err := w.neighbourMatch(ctx, book)
		if err != nil {
			return err
		}

		if match.IssueID == 0 {
			continue
		}

		match.BookID, match.Modified, match.Size = book.ID, book.Modified, book.Size
		match.Version, match.Reason = w.version, reasonName

		if err := database.SaveCoverMatch(ctx, w.db, match); err != nil {
			return err
		}

		log.Printf("Cover recognition: %q is %s #%s, %s, by its neighbours", book.RelativePath, match.Series, match.Number, match.Publisher)
	}

	return nil
}

func (w *Worker) neighbourMatch(ctx context.Context, book database.BookRecord) (database.CoverMatch, error) {
	var none database.CoverMatch

	q, reason := parseName(book.RelativePath)
	number, err := strconv.Atoi(q.number)

	if reason != "" || err != nil {
		return none, nil
	}

	folder, err := database.FolderCoverMatches(ctx, w.db, book)
	if err != nil {
		return none, err
	}

	var nearest *database.FolderCoverMatch
	count, distance := 0, maxNeighbour+1

	for i := range folder {
		n := &folder[i]
		other, _ := parseName(n.RelativePath)
		value, err := strconv.Atoi(n.Number)

		// The names must count like the series does.
		if err != nil || other.number != n.Number || !slices.Equal(other.tokens, q.tokens) {
			continue
		}

		d := max(value-number, number-value)
		if d == 0 || d > maxNeighbour {
			continue
		}

		if nearest != nil && !sameRun(nearest.CoverMatch, n.CoverMatch) {
			return none, nil
		}

		count++

		if d < distance {
			nearest, distance = n, d
		}
	}

	if count < 2 {
		return none, nil
	}

	candidates, err := w.provider.FindCoverCandidates(ctx, q.tokens, q.number)
	if err != nil {
		return none, err
	}

	series, err := w.provider.SeriesOfIssue(ctx, nearest.IssueID)
	if err != nil {
		return none, err
	}

	var found *offline.CoverCandidate

	for i := range candidates {
		c := &candidates[i]

		if sameRun(nearest.CoverMatch, database.CoverMatch{
			Series: c.Series, Publisher: c.Publisher, Language: c.Language, StartYear: c.StartYear,
		}) && (found == nil || c.SeriesID == series) {
			found = c
		}
	}

	if found == nil {
		return none, nil
	}

	return w.matchOf(ctx, *found, 0)
}

// sameRun treats parallel editions of a series as one.
func sameRun(a, b database.CoverMatch) bool {
	return a.Series == b.Series && a.Publisher == b.Publisher && a.Language == b.Language &&
		(a.StartYear == nil) == (b.StartYear == nil) &&
		(a.StartYear == nil || *a.StartYear == *b.StartYear)
}
