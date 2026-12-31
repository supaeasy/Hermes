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
// an id, all of them. Nothing else starts this check.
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

	match, err := w.identifyIntensively(ctx, book)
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

	match.Reason = reasonIntensive

	if err := w.save(ctx, book, match); err != nil {
		return err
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

// identifyIntensively compares the first pages with the covers of issues
// that share only a part of the title.
func (w *Worker) identifyIntensively(ctx context.Context, book database.BookRecord) (database.CoverMatch, error) {
	var match database.CoverMatch

	first, inner, err := w.pageHashes(book)
	if err != nil {
		// Repeating this would not help.
		log.Printf("Intensive check of %q: %v", book.RelativePath, err)
		return match, nil
	}

	q := intensiveQuery(book.RelativePath)

	candidates, err := w.provider.FindSimilarIssues(ctx, q.tokens, q.numbers())
	if err != nil {
		return match, err
	}

	ranked := q.rank(candidates, nil)

	best, distance, _, err := w.compare(ctx, ranked[:min(len(ranked), intensiveCandidates)], intensiveCovers,
		func(c offline.CoverCandidate, published hash) int {
			d := nearest(first, published)

			// A translation shows the covers of its originals inside.
			if q.language == "" || c.Language == q.language {
				d = min(d, nearest(inner, published)+innerPenalty)
			}

			return d
		})

	if err != nil || best == nil {
		return match, err
	}

	return w.matchOf(ctx, best.CoverCandidate, distance)
}

// pageHashes reads the first page and the ones after it.
func (w *Worker) pageHashes(book database.BookRecord) (first, inner []hash, err error) {
	comic, err := w.openArchive(book)
	if err != nil {
		return nil, nil, err
	}

	defer comic.Close()

	for i := range min(comic.PageCount(), intensivePages) {
		// A damaged page does not rule out the next one.
		page, err := decodePage(comic, i)
		if err != nil {
			continue
		}

		if i == 0 {
			first = coverHashes(page)
			continue
		}

		for _, h := range coverHashes(page) {
			if h.distance(hash{}) >= flatBits {
				inner = append(inner, h)
			}
		}
	}

	if len(first)+len(inner) == 0 {
		return nil, nil, errors.New("no readable page")
	}

	return first, inner, nil
}
