package coverid

import (
	"context"
	"database/sql"
	"errors"
	"image"
	"log"
	"os"
	"strings"
	"time"

	"hermes/internal/activity"
	"hermes/internal/database"
	"hermes/internal/offline"
	"hermes/internal/thumbnail"
)

const (
	gcdAddress = "https://www.comics.org"

	// Raise algorithm to check unmatched comics again.
	algorithm = "1"

	idleInterval  = 5 * time.Minute
	pauseInterval = time.Second

	// Bounds the requests spent on one comic.
	maxCandidates = 8
)

// Worker identifies comics one after another in the background.
type Worker struct {
	db       *sql.DB
	provider *offline.Provider
	client   *client
	version  string
	// Series found per title, so later issues need one request.
	known map[string]map[int64]bool
}

// New prepares a worker. Without a login the Grand Comics
// Database allows 30 requests per hour, with one 2000 per day.
func New(db *sql.DB, provider *offline.Provider, username, password string) (*Worker, error) {
	client, err := newClient(gcdAddress, username, password)
	if err != nil {
		return nil, err
	}

	return &Worker{
		db: db, provider: provider, client: client,
		version: algorithm + ":" + provider.Snapshot,
		known:   make(map[string]map[int64]bool),
	}, nil
}

// Run checks all comics without embedded metadata, then waits
// for new ones until cancellation.
func (w *Worker) Run(ctx context.Context) {
	after := ""

	for ctx.Err() == nil {
		wait := pauseInterval

		if !activity.Reader.Busy() {
			next, err := w.step(ctx, after)
			after = next

			var pause waitError

			switch {
			case errors.Is(err, sql.ErrNoRows):
				after, wait = "", idleInterval
			case errors.As(err, &pause):
				log.Printf("Cover recognition paused for %s: %s", pause.wait.Round(time.Second), pause.reason)
				wait = pause.wait
			case err != nil && ctx.Err() == nil:
				log.Printf("Cover recognition: %v", err)
				wait = time.Minute
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// step handles the next comic and returns its path as the new
// position. Comics without a generated cover are skipped until
// the next pass.
func (w *Worker) step(ctx context.Context, after string) (string, error) {
	book, err := database.NextBookForCoverMatch(ctx, w.db, w.version, after)
	if err != nil {
		return after, err
	}

	file, err := os.Open(thumbnail.CoverPath(book.ID, book.Modified, book.Size))
	if errors.Is(err, os.ErrNotExist) {
		return book.RelativePath, nil
	}

	if err != nil {
		return book.RelativePath, err
	}

	defer file.Close()

	cover, _, err := image.Decode(file)
	if err != nil {
		return book.RelativePath, err
	}

	match, err := w.identify(ctx, book.RelativePath, coverHashes(cover))
	if err != nil {
		return book.RelativePath, err
	}

	match.BookID, match.Modified, match.Size = book.ID, book.Modified, book.Size
	match.Version = w.version

	if err := database.SaveCoverMatch(ctx, w.db, match); err != nil {
		return book.RelativePath, err
	}

	if match.IssueID > 0 {
		log.Printf("Cover recognition: %q is %s #%s (%s), distance %d", book.RelativePath, match.Series, match.Number, match.Publisher, match.Distance)
	} else {
		log.Printf("Cover recognition: no match for %q", book.RelativePath)
	}

	return book.RelativePath, nil
}

// identify returns a match without IssueID when no cover fits.
func (w *Worker) identify(ctx context.Context, name string, local []hash) (database.CoverMatch, error) {
	var match database.CoverMatch

	q, ok := parseName(name)
	if !ok {
		return match, nil
	}

	candidates, err := w.provider.FindCoverCandidates(ctx, q.tokens, q.number)
	if err != nil {
		return match, err
	}

	title := strings.Join(q.tokens, " ")
	ranked := q.rank(candidates, w.known[title])

	var best *scored
	distance := maxDistance + 1
	matchedScore := 0

	for i := range ranked[:min(len(ranked), maxCandidates)] {
		c := &ranked[i]

		// Equally likely editions still have to be compared.
		if best != nil && c.score < matchedScore {
			break
		}

		covers, err := w.client.covers(ctx, c.SeriesID, c.Number)
		if err != nil {
			return match, err
		}

		for _, published := range covers {
			for _, own := range local {
				if d := own.distance(published); d < distance {
					if best == nil {
						matchedScore = c.score
					}
					best, distance = c, d
				}
			}
		}
	}

	if best == nil {
		return match, nil
	}

	if w.known[title] == nil {
		w.known[title] = make(map[int64]bool)
	}
	w.known[title][best.SeriesID] = true

	match = database.CoverMatch{
		IssueID: best.IssueID, Series: best.Series, Number: best.Number,
		Publisher: best.Publisher, Language: best.Language,
		StartYear: best.StartYear, Distance: distance,
	}

	if year := issueYear(best.Date); year > 0 {
		match.Year = &year
	}

	return match, nil
}
