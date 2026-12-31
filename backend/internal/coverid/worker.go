package coverid

import (
	"context"
	"database/sql"
	"errors"
	"image"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"hermes/internal/activity"
	"hermes/internal/database"
	"hermes/internal/offline"
	"hermes/internal/thumbnail"
)

const (
	gcdAddress = "https://www.comics.org"

	// Raise algorithm to check unmatched comics again.
	algorithm = "5"

	idleInterval  = 5 * time.Minute
	pauseInterval = time.Second

	// Failed requests are repeated after 30 seconds, then after
	// increasing pauses of up to eight minutes.
	retryInterval = 30 * time.Second

	// Bounds the requests spent on one comic.
	maxCandidates = 8
	maxCovers     = 12
)

// Worker identifies comics one after another in the background.
type Worker struct {
	db       *sql.DB
	provider *offline.Provider
	client   *client
	version  string
	// Series found per title, so later issues need one request.
	known   map[string]map[int64]bool
	control control
	read    textReader

	// Comics waiting for the intensive check, the first is in progress.
	intensiveMu       sync.Mutex
	intensive         []string
	intensiveFailures int

	metronMu    sync.Mutex
	metronError string

	// Covers of issues not in the library, loaded on request.
	coverMu      sync.Mutex
	coverBlocked time.Time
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
		control: control{state: StateIdle, wake: make(chan struct{}, 1)},
		read:    newTextReader(),
	}, nil
}

// Run checks all comics without embedded metadata, then waits
// for new ones until cancellation.
func (w *Worker) Run(ctx context.Context) {
	after := ""
	failures := 0

	// Until then the database accepts no requests. Linking original
	// issues needs none and goes on.
	var blocked time.Time
	reason := ""

	if err := w.addFranchises(ctx); err != nil && ctx.Err() == nil {
		log.Printf("Cover recognition franchises: %v", err)
	}

	if err := w.linkCollections(ctx); err != nil && ctx.Err() == nil {
		log.Printf("Original issues of collections: %v", err)
	}

	for ctx.Err() == nil {
		wait := idleInterval

		switch {
		case w.control.isPaused():
			w.control.set(StatePaused, "", "", 0)
		case activity.Reader.Busy():
			wait = pauseInterval
			w.control.set(StateWaiting, "", "Waiting while a comic is being read", wait)
		default:
			if err := w.describe(ctx); err != nil && ctx.Err() == nil {
				log.Printf("Comic details: %v", err)
			}

			next, err := after, error(sql.ErrNoRows)

			remaining := time.Until(blocked)
			if remaining <= 0 {
				next, err = w.step(ctx, after)
			}

			// Link original issues while no comic can be identified.
			if errors.Is(err, sql.ErrNoRows) {
				if err := w.inferNeighbours(ctx); err != nil && ctx.Err() == nil {
					log.Printf("Cover recognition by neighbours: %v", err)
				}

				err = w.linkNext(ctx)

				if remaining <= 0 {
					next = ""
				} else if errors.Is(err, sql.ErrNoRows) {
					wait = remaining
					w.control.set(StateWaiting, "", reason, wait)
					break
				}
			}

			var request requestError

			switch {
			case err == nil:
				after, failures, wait = next, 0, pauseInterval
			case errors.Is(err, sql.ErrNoRows):
				after, failures = "", 0
				w.control.set(StateIdle, "", "", 0)
			case ctx.Err() != nil:
				return
			default:
				wait = retryInterval << min(failures, 4)
				failures++

				if errors.As(err, &request) && request.wait > 0 {
					blocked, reason = time.Now().Add(request.wait), request.reason
					wait = pauseInterval
				} else if failures%3 == 0 {
					// Do not let one comic block all others.
					after = next
				}

				w.control.set(StateWaiting, "", err.Error(), wait)
				log.Printf("Cover recognition continues in %s: %v", max(wait, time.Until(blocked)).Round(time.Second), err)
			}
		}

		select {
		case <-ctx.Done():
		case <-w.control.wake:
			blocked = time.Time{}
		case <-time.After(wait):
		}
	}
}

// step handles the next comic and returns its path as the new
// position. Comics without a generated cover are skipped until
// the next pass.
func (w *Worker) step(ctx context.Context, after string) (string, error) {
	if waiting := w.intensiveQueue(); len(waiting) > 0 {
		return after, w.intensiveStep(ctx, waiting[0])
	}

	book, err := database.NextBookForCoverMatch(ctx, w.db, w.version, after)
	if err != nil {
		return after, err
	}

	w.control.set(StateWorking, book.RelativePath, "", 0)

	local, err := localHashes(book)
	if errors.Is(err, os.ErrNotExist) {
		return book.RelativePath, nil
	}

	if err != nil {
		return book.RelativePath, err
	}

	match, err := w.identify(ctx, book.RelativePath, local)
	if err != nil {
		return book.RelativePath, err
	}

	return book.RelativePath, w.save(ctx, book, match)
}

// save stores and logs the result of a check.
func (w *Worker) save(ctx context.Context, book database.BookRecord, match database.CoverMatch) error {
	match.BookID, match.Modified, match.Size = book.ID, book.Modified, book.Size
	match.Version = w.version

	if err := database.SaveCoverMatch(ctx, w.db, match); err != nil {
		return err
	}

	// Otherwise these count as still to be linked until all are identified.
	if ownStories.MatchString(match.Series) {
		if _, err := database.SetNoOriginals(ctx, w.db, book.ID); err != nil {
			return err
		}
	}

	if match.IssueID > 0 {
		start := "?"
		if match.StartYear != nil {
			start = strconv.Itoa(*match.StartYear)
		}
		log.Printf("Cover recognition: %q is %s (%s) #%s, %s, distance %d", book.RelativePath, match.Series, start, match.Number, match.Publisher, match.Distance)
	} else {
		log.Printf("Cover recognition: no match for %q (%s)", book.RelativePath, match.Reason)
	}

	return nil
}

// localHashes reads the generated cover of a comic.
func localHashes(book database.BookRecord) ([]hash, error) {
	file, err := os.Open(thumbnail.CoverPath(book.ID, book.Modified, book.Size))
	if err != nil {
		return nil, err
	}

	defer file.Close()

	cover, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}

	return coverHashes(cover), nil
}

// identify returns a match without IssueID when no cover fits.
func (w *Worker) identify(ctx context.Context, name string, local []hash) (database.CoverMatch, error) {
	var match database.CoverMatch

	q, reason := parseName(name)
	if reason != "" {
		match.Reason = reason
		return match, nil
	}

	candidates, err := w.provider.FindCoverCandidates(ctx, q.tokens, q.number)
	if err != nil {
		return match, err
	}

	if q.decimal != "" {
		more, err := w.provider.FindCoverCandidates(ctx, q.tokens, q.decimal)
		if err != nil {
			return match, err
		}

		candidates = append(candidates, more...)
	}

	if len(candidates) == 0 {
		match.Reason = reasonTitle
		return match, nil
	}

	title := strings.Join(q.tokens, " ")
	ranked := q.rank(candidates, w.known[title])

	best, distance, uncovered, err := w.compare(ctx, ranked[:min(len(ranked), maxCandidates)], maxCovers,
		func(_ offline.CoverCandidate, published hash) int { return nearest(local, published) })
	if err != nil {
		return match, err
	}

	if best == nil {
		if c := q.onlyByName(uncovered); c != nil {
			match, err := w.matchOf(ctx, *c, 0)
			match.Reason = reasonName

			return match, err
		}

		match.Reason = reasonCover
		return match, nil
	}

	if w.known[title] == nil {
		w.known[title] = make(map[int64]bool)
	}
	w.known[title][best.SeriesID] = true

	return w.matchOf(ctx, best.CoverCandidate, distance)
}

// compare returns the candidate with the closest cover, nil if none is
// close enough, and the candidates without a published one.
func (w *Worker) compare(
	ctx context.Context,
	ranked []scored,
	limit int,
	distanceTo func(offline.CoverCandidate, hash) int,
) (best *scored, distance int, uncovered []offline.CoverCandidate, err error) {
	distance = maxDistance + 1
	matchedScore := 0

	for i := range ranked {
		c := &ranked[i]

		// Equally likely editions still have to be compared.
		if best != nil && c.score < matchedScore {
			break
		}

		covers, err := w.client.covers(ctx, c.SeriesID, c.Number, limit)
		if err != nil {
			return nil, 0, nil, err
		}

		if len(covers) == 0 {
			uncovered = append(uncovered, c.CoverCandidate)
		}

		for _, published := range covers {
			if d := distanceTo(c.CoverCandidate, published); d < distance {
				if best == nil {
					matchedScore = c.score
				}
				best, distance = c, d
			}
		}
	}

	return best, distance, uncovered, nil
}

func (w *Worker) matchOf(
	ctx context.Context,
	c offline.CoverCandidate,
	distance int,
) (database.CoverMatch, error) {
	match := database.CoverMatch{
		IssueID: c.IssueID, Series: c.Series, Number: issueNumber(c.Number),
		Publisher: c.Publisher, Language: c.Language,
		StartYear: c.StartYear, Distance: distance,
	}

	if year := issueYear(c.Date); year > 0 {
		match.Year = &year
	}

	var err error
	match.Franchise, err = w.provider.ForeignFranchise(ctx, c.IssueID)

	return match, err
}

// addFranchises completes matches made by older versions.
func (w *Worker) addFranchises(ctx context.Context) error {
	matches, err := database.MatchesWithoutFranchise(ctx, w.db)
	if err != nil {
		return err
	}

	for book, issue := range matches {
		franchise, err := w.provider.ForeignFranchise(ctx, issue)
		if err != nil {
			return err
		}

		if err := database.SetCoverFranchise(ctx, w.db, book, franchise); err != nil {
			return err
		}
	}

	return nil
}

// issueNumber removes the brackets GCD puts around numbers that
// are not printed. "[nn]" means there is none.
func issueNumber(number string) string {
	number = strings.Trim(number, "[]")
	if strings.EqualFold(number, "nn") {
		return ""
	}

	return number
}
