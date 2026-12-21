package coverid

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"hermes/internal/thumbnail"
)

// ErrNoCover means the Grand Comics Database has no cover for an issue.
var ErrNoCover = errors.New("no published cover")

// LimitError means the request limit of the Grand Comics Database is
// reached; covers can be loaded again after Wait.
type LimitError struct{ Wait time.Duration }

func (e LimitError) Error() string { return "Grand Comics Database request limit reached" }

// ErrNotCached means a cover has not been loaded yet.
var ErrNotCached = errors.New("cover not loaded yet")

func catalogCoverName(issueID int64) (string, string) {
	directory := filepath.Join(thumbnail.CacheDirectory(), "catalog-covers")
	return directory, filepath.Join(directory, strconv.FormatInt(issueID, 10))
}

// CachedCatalogCover returns a cover loaded before, without requests.
func CachedCatalogCover(issueID int64) ([]byte, error) {
	_, name := catalogCoverName(issueID)

	if data, err := os.ReadFile(name + ".jpg"); err == nil {
		return data, nil
	}

	if _, err := os.Stat(name + ".none"); err == nil {
		return nil, ErrNoCover
	}

	return nil, ErrNotCached
}

// CatalogCover returns the published cover of a catalog issue. Covers
// are kept on disk, so each one is requested only once.
func (w *Worker) CatalogCover(ctx context.Context, issueID int64) ([]byte, error) {
	directory, name := catalogCoverName(issueID)

	cached := func() ([]byte, error, bool) {
		data, err := CachedCatalogCover(issueID)
		return data, err, !errors.Is(err, ErrNotCached)
	}

	if data, err, ok := cached(); ok {
		return data, err
	}

	// One request at a time keeps the request limit predictable.
	w.coverMu.Lock()
	defer w.coverMu.Unlock()

	if data, err, ok := cached(); ok {
		return data, err
	}

	if wait := time.Until(w.coverBlocked); wait > 0 {
		return nil, LimitError{wait}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	data, err := w.client.issueCover(ctx, issueID)

	var request requestError
	if errors.As(err, &request) && request.wait > 0 {
		w.coverBlocked = time.Now().Add(request.wait)
		return nil, LimitError{request.wait}
	}

	if err := os.MkdirAll(directory, 0o750); err != nil {
		return nil, err
	}

	if errors.Is(err, ErrNoCover) {
		_ = os.WriteFile(name+".none", nil, 0o640)
		return nil, err
	}

	if err != nil {
		return nil, err
	}

	partial := name + ".part"
	if err := os.WriteFile(partial, data, 0o640); err != nil {
		return nil, err
	}

	return data, os.Rename(partial, name+".jpg")
}

// issueCover downloads the cover of one issue.
func (c *client) issueCover(ctx context.Context, issueID int64) ([]byte, error) {
	data, err := c.get(ctx, c.base.JoinPath("api/v2/issues", strconv.FormatInt(issueID, 10)+"/").String(), true)
	if err != nil {
		return nil, err
	}

	var issue struct {
		CoverURL string `json:"cover_url"`
	}

	if err := json.Unmarshal(data, &issue); err != nil {
		return nil, requestError{reason: "Unexpected Grand Comics Database response"}
	}

	if issue.CoverURL == "" {
		return nil, ErrNoCover
	}

	if !c.trusted(issue.CoverURL) {
		return nil, fmt.Errorf("untrusted cover address")
	}

	cover, err := c.get(ctx, issue.CoverURL, false)
	if err != nil {
		return nil, err
	}

	config, _, err := image.DecodeConfig(bytes.NewReader(cover))
	if err != nil || config.Width*config.Height > maxCoverPixels {
		return nil, ErrNoCover
	}

	return cover, nil
}
