package coverid

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"image"
	"log"
	"strings"

	"hermes/internal/database"
	"hermes/internal/offline"
)

const (
	// maxChoices bounds the list an administrator chooses from.
	maxChoices = 30
	// maxSimilarDistance is about the middle between equal covers and
	// unrelated ones, which differ in 128 of 256 bits on average.
	maxSimilarDistance = 100
)

// Choice is a catalog issue an administrator can assign to a comic.
type Choice struct {
	IssueID   int64  `json:"issueId"`
	Series    string `json:"series"`
	StartYear *int   `json:"startYear"`
	Number    string `json:"number"`
	Title     string `json:"title"`
	Publisher string `json:"publisher"`
	Date      string `json:"date"`
	Language  string `json:"language"`
	// SuggestedPage is the page whose cover the intensive check found to be
	// this issue, zero for all other issues.
	SuggestedPage int `json:"suggestedPage"`
}

// choiceQuery reads more from a name than parseName, because nothing is
// assigned without a look at the result.
func choiceQuery(name string) query {
	q, reason := parseName(name)

	// The volume of a collection may be in the catalog.
	if reason == reasonRange {
		q, _ = parseName(issueRangePattern.ReplaceAllString(cleanName(name), " ") + ".x")
	}

	var tokens []string

	for _, token := range q.tokens {
		if volume := volumeToken.FindStringSubmatch(token); volume != nil && q.number == "" {
			q.number = volume[1]
		} else if yearToken.MatchString(token) && q.year == 0 && len(q.tokens) > 1 {
			q.year = issueYear(token)
		} else {
			tokens = append(tokens, token)
		}
	}

	q.tokens = tokens

	return q
}

// numbers returns the possible readings of the number.
func (q query) numbers() []string {
	var numbers []string

	for _, number := range []string{q.number, q.decimal} {
		if number != "" {
			numbers = append(numbers, number)
		}
	}

	return numbers
}

// Choices lists the catalog issues closest to a search or, without one,
// to the name of the comic. Then a suggestion comes first. It sends no
// requests.
func (w *Worker) Choices(ctx context.Context, book database.BookRecord, search string) ([]Choice, error) {
	name := book.RelativePath

	if search = strings.TrimSpace(search); search != "" {
		// Not a path, and "23.1" has no extension.
		name = strings.NewReplacer("/", " ", "\\", " ").Replace(search) + ".x"
	}

	q := choiceQuery(name)

	candidates, err := w.provider.FindSimilarIssues(ctx, q.tokens, q.numbers())
	if err != nil {
		return nil, err
	}

	ranked := q.rank(candidates, nil)
	result := make([]Choice, 0, maxChoices)

	var suggested int64

	if search == "" {
		issueID, page, err := database.CoverSuggestion(ctx, w.db, book)
		if err != nil {
			return nil, err
		}

		if issueID > 0 {
			issue, err := w.provider.CandidateIssue(ctx, issueID)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}

			if err == nil {
				choice := choiceOf(issue)
				choice.SuggestedPage = page
				result, suggested = append(result, choice), issueID
			}
		}
	}

	for _, c := range ranked[:min(len(ranked), maxChoices)] {
		if c.IssueID != suggested {
			result = append(result, choiceOf(c.CoverCandidate))
		}
	}

	return result, nil
}

func choiceOf(c offline.CoverCandidate) Choice {
	return Choice{
		IssueID: c.IssueID, Series: c.Series, StartYear: c.StartYear, Number: issueNumber(c.Number),
		Title: c.Title, Publisher: c.Publisher, Date: c.Date, Language: c.Language,
	}
}

// Similarity compares the cover of a comic with a published cover that
// was loaded before: "same", "similar" or "different".
func Similarity(book database.BookRecord, issueID int64) (string, error) {
	data, err := CachedCatalogCover(issueID)
	if err != nil {
		return "", err
	}

	published, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}

	local, err := localHashes(book)
	if err != nil {
		return "", err
	}

	distance := 256
	for _, other := range publishedHashes(published) {
		distance = min(distance, nearest(local, other))
	}

	switch {
	case distance <= maxDistance:
		return "same", nil
	case distance <= maxSimilarDistance:
		return "similar", nil
	default:
		return "different", nil
	}
}

// Assign identifies a comic by hand. Recognition never replaces this.
// An unknown issue is sql.ErrNoRows.
func (w *Worker) Assign(ctx context.Context, book database.BookRecord, issueID int64) error {
	issue, err := w.provider.CandidateIssue(ctx, issueID)
	if err != nil {
		return err
	}

	match, err := w.matchOf(ctx, issue, 0)
	if err != nil {
		return err
	}

	match.BookID, match.Modified, match.Size = book.ID, book.Modified, book.Size
	match.Version, match.Reason = w.version, reasonManual

	if err := database.SaveCoverMatch(ctx, w.db, match); err != nil {
		return err
	}

	log.Printf("Cover recognition: %q is %s #%s, %s, chosen by hand", book.RelativePath, match.Series, match.Number, match.Publisher)

	// Descriptions and original issues are looked up next.
	w.control.signal()

	return nil
}

// AssignOwn puts a comic that the catalog does not list, such as a fan
// edition, into an own series. Recognition never replaces this. Comics
// with the same series, publisher and start year belong together.
func (w *Worker) AssignOwn(
	ctx context.Context,
	book database.BookRecord,
	series, number, publisher string,
	startYear *int,
) error {
	if err := database.SaveCoverMatch(ctx, w.db, database.CoverMatch{
		BookID: book.ID, Modified: book.Modified, Size: book.Size,
		Version: w.version, Reason: database.OwnMatch,
		Series: series, Number: number, Publisher: publisher, StartYear: startYear,
	}); err != nil {
		return err
	}

	log.Printf("Cover recognition: %q is %s #%s, %s, own series", book.RelativePath, series, number, publisher)

	w.control.signal()

	return nil
}
