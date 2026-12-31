package coverid

import (
	"context"
	"errors"
	"log"
	"path"
	"slices"
	"strings"

	"hermes/internal/database"
	"hermes/internal/offline"
)

const (
	// intensivePages are compared, since a variant cover often follows
	// the first one.
	intensivePages = 6
	// Bounds the requests and images spent on one comic.
	intensiveCandidates = 16
	intensiveCovers     = 40

	// innerPenalty makes later pages match only up to a distance of 64.
	// Of 480 such pages, covers printed inside reached 62 and all others
	// at least 84.
	innerPenalty = 12
	// flatBits is less than any cover has. Empty pages have hardly any.
	flatBits = 60

	// intensiveTries keeps one comic from blocking all others.
	intensiveTries = 3
)

// CheckIntensively queues a comic that was not identified or, without
// an id, all without a suggestion. Nothing else starts this check, and an
// administrator decides on its result.
// shortcut: the queue is lost on a restart, store it if that hurts.
func (w *Worker) CheckIntensively(ctx context.Context, bookID string) error {
	books, err := database.UnidentifiedBooks(ctx, w.db, w.version, bookID)
	if err != nil {
		return err
	}

	w.intensiveMu.Lock()
	for _, book := range books {
		if !slices.Contains(w.intensive, book.ID) {
			w.intensive = append(w.intensive, book.ID)
		}
	}
	w.intensiveMu.Unlock()

	w.control.signal()

	return nil
}

// intensiveQueue returns the comics waiting for the intensive check.
func (w *Worker) intensiveQueue() []string {
	w.intensiveMu.Lock()
	defer w.intensiveMu.Unlock()

	return append([]string{}, w.intensive...)
}

func (w *Worker) finishIntensive() {
	w.intensiveMu.Lock()
	defer w.intensiveMu.Unlock()

	w.intensive, w.intensiveFailures = w.intensive[1:], 0
}

// intensiveStep checks the first comic of the queue. It stays there while
// the request limit is reached.
func (w *Worker) intensiveStep(ctx context.Context, bookID string) error {
	books, err := database.UnidentifiedBooks(ctx, w.db, w.version, bookID)
	if err != nil {
		return err
	}

	// Identified by hand or removed in the meantime.
	if len(books) == 0 {
		w.finishIntensive()
		return nil
	}

	book := books[0]
	w.control.set(StateWorking, book.RelativePath, "", 0)

	issue, page, err := w.suggest(ctx, book)
	if err != nil {
		var request requestError
		if ctx.Err() != nil || errors.As(err, &request) && request.wait > 0 {
			return err
		}

		if w.intensiveFailures++; w.intensiveFailures == intensiveTries {
			log.Printf("Intensive check of %q given up", book.RelativePath)
			w.finishIntensive()
		}

		return err
	}

	if err := database.SaveCoverMatch(ctx, w.db, database.CoverMatch{
		BookID: book.ID, Modified: book.Modified, Size: book.Size, Version: w.version,
		Reason: reasonIntensive, SuggestedIssue: issue.IssueID, SuggestedPage: page,
	}); err != nil {
		return err
	}

	if page > 0 {
		log.Printf("Intensive check of %q suggests %s #%s, %s, by page %d", book.RelativePath, issue.Series, issueNumber(issue.Number), issue.Publisher, page)
	} else {
		log.Printf("Intensive check of %q found nothing", book.RelativePath)
	}

	w.finishIntensive()

	return nil
}

// intensiveQuery also takes hints from the folder.
func intensiveQuery(relativePath string) query {
	relativePath = strings.ReplaceAll(relativePath, "\\", "/")
	folder := path.Dir(relativePath)

	q := choiceQuery(relativePath)
	if !wordPattern.MatchString(strings.Join(q.tokens, " ")) {
		// A file such as "02.cbr" is named by its folder.
		q = choiceQuery(path.Base(folder) + " " + path.Base(relativePath))
	}

	if q.publisher == "" && q.language == "" {
		q.publisher, q.language = edition(folder)
	}

	return q
}

// suggest compares the first pages with the covers of issues that share
// only a part of the title. The page is zero if none fits.
func (w *Worker) suggest(ctx context.Context, book database.BookRecord) (issue offline.CoverCandidate, page int, err error) {
	pages, err := w.pageHashes(book)
	if err != nil {
		// Repeating this would not help.
		log.Printf("Intensive check of %q: %v", book.RelativePath, err)
		return issue, 0, nil
	}

	q := intensiveQuery(book.RelativePath)

	candidates, err := w.provider.FindSimilarIssues(ctx, q.tokens, q.numbers())
	if err != nil {
		return issue, 0, err
	}

	ranked := q.rank(candidates, nil)

	best, _, _, err := w.compare(ctx, ranked[:min(len(ranked), intensiveCandidates)], intensiveCovers,
		func(c offline.CoverCandidate, published hash) (int, int) {
			distance, page := nearest(pages[0], published), 1

			// A translation shows the covers of its originals inside.
			if q.language == "" || c.Language == q.language {
				for i, inner := range pages[1:] {
					if d := nearest(inner, published) + innerPenalty; d < distance {
						distance, page = d, i+2
					}
				}
			}

			return distance, page
		})

	if err != nil || best == nil {
		return issue, 0, err
	}

	return best.CoverCandidate, best.page, nil
}

// pageHashes reads the first pages. Unreadable and empty ones have no hashes.
func (w *Worker) pageHashes(book database.BookRecord) ([][]hash, error) {
	comic, err := w.openArchive(book)
	if err != nil {
		return nil, err
	}

	defer comic.Close()

	pages := make([][]hash, max(1, min(comic.PageCount(), intensivePages)))
	readable := false

	for i := range pages {
		// A damaged page does not rule out the next one.
		page, err := decodePage(comic, i)
		if err != nil {
			continue
		}

		readable = true

		for _, h := range coverHashes(page) {
			if h.distance(hash{}) >= flatBits {
				pages[i] = append(pages[i], h)
			}
		}
	}

	if !readable {
		return nil, errors.New("no readable page")
	}

	return pages, nil
}
