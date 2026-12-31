package coverid

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"hermes/internal/database"
)

// State says what the worker is doing.
type State string

const (
	StateOff     State = "off"
	StatePaused  State = "paused"
	StateWorking State = "working"
	StateReading State = "reading"
	StateWaiting State = "waiting"
	StateIdle    State = "idle"
)

// Status is shown to administrators.
type Status struct {
	database.CoverMatchStats
	database.ContentsStats
	State   State  `json:"state"`
	Current string `json:"current"`
	// Message explains why the worker is off or waiting, or names
	// the page being read.
	Message string `json:"message"`
	// WaitSeconds is the remaining time in the waiting state.
	WaitSeconds int  `json:"waitSeconds"`
	Login       bool `json:"login"`
	// Intensive lists the comics waiting for the intensive check.
	Intensive []string `json:"intensive"`
}

// control holds the live state shared with HTTP handlers.
type control struct {
	mu      sync.Mutex
	paused  bool
	state   State
	current string
	message string
	until   time.Time
	wake    chan struct{}
}

func (c *control) set(state State, current, message string, wait time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.state, c.current, c.message = state, current, message
	c.until = time.Now().Add(wait)
}

func (c *control) isPaused() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.paused
}

func (c *control) signal() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Pause stops after the current comic.
func (w *Worker) Pause() {
	w.control.mu.Lock()
	w.control.paused = true
	w.control.mu.Unlock()
	w.control.signal()
}

// Resume continues immediately, even during a waiting period.
func (w *Worker) Resume() {
	w.control.mu.Lock()
	w.control.paused = false
	w.control.mu.Unlock()
	w.control.signal()
}

// Retry checks all comics again that were not identified.
func (w *Worker) Retry() (int64, error) {
	count, err := database.RetryCoverMatches(w.db)
	w.control.signal()

	return count, err
}

// Results lists matches or the comics that were not identified. Those
// with a suggestion name the suggested issue.
func (w *Worker) Results(ctx context.Context, matched bool) ([]database.CoverMatchEntry, error) {
	entries, err := database.ListCoverMatches(w.db, w.version, matched)
	if err != nil {
		return nil, err
	}

	for i := range entries {
		e := &entries[i]
		if e.SuggestedIssue == 0 {
			continue
		}

		issue, err := w.provider.CandidateIssue(ctx, e.SuggestedIssue)
		if errors.Is(err, sql.ErrNoRows) {
			// A newer catalog may have dropped it.
			e.SuggestedIssue = 0
			continue
		}

		if err != nil {
			return nil, err
		}

		e.Series, e.Number, e.Publisher, e.StartYear = issue.Series, issueNumber(issue.Number), issue.Publisher, issue.StartYear
	}

	return entries, nil
}

// Status combines the live state with stored results.
func (w *Worker) Status() (Status, error) {
	stats, err := database.GetCoverMatchStats(w.db, w.version)
	if err != nil {
		return Status{}, err
	}

	contents, err := database.GetContentsStats(w.db, w.contentsVersion())
	if err != nil {
		return Status{}, err
	}

	c := &w.control
	c.mu.Lock()
	defer c.mu.Unlock()

	result := Status{
		CoverMatchStats: stats, ContentsStats: contents, State: c.state, Current: c.current,
		Message: c.message, Login: w.client.username != "",
		Intensive: w.intensiveQueue(),
	}

	if c.state == StateWaiting {
		result.WaitSeconds = max(0, int(time.Until(c.until).Seconds()))
	}

	// The comic in progress is still finished after a pause.
	if c.paused && c.state != StateWorking && c.state != StateReading {
		result.State = StatePaused
	}

	return result, nil
}
