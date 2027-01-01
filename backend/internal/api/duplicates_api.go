package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"hermes/internal/activity"
	"hermes/internal/database"
	"hermes/internal/librarysecurity"
)

// fileComparison hashes comics of equal size in the background.
type fileComparison struct {
	mu      sync.Mutex
	running bool
	// unreadable holds the version of each file that could not be read.
	unreadable map[string]int64
}

type duplicatesResult struct {
	// Pending of Total files still have to be read. The groups are empty
	// until then.
	Pending int `json:"pending"`
	Total   int `json:"total"`
	// Identical groups have the same content, the comic to keep is first.
	Identical [][]database.BookRecord `json:"identical"`
	// Different groups hold the same issue in files of different content.
	Different [][]database.BookRecord `json:"different"`
}

// toCompare lists the files that still have to be read.
func (c *fileComparison) toCompare(ctx context.Context, a *API) ([]database.BookRecord, int, error) {
	books, total, err := database.FilesToCompare(ctx, a.db)

	c.mu.Lock()
	defer c.mu.Unlock()

	var open []database.BookRecord
	for _, book := range books {
		if c.unreadable[book.ID] != book.Modified {
			open = append(open, book)
		}
	}

	return open, total, err
}

// start reads the files unless that is already going on.
func (c *fileComparison) start(a *API) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.running {
		return
	}

	c.running = true

	go func() {
		c.run(context.Background(), a)

		c.mu.Lock()
		c.running = false
		c.mu.Unlock()
	}()
}

func (c *fileComparison) run(ctx context.Context, a *API) {
	books, _, err := c.toCompare(ctx, a)
	if err != nil {
		log.Printf("Compare files: %v", err)
		return
	}

	for _, book := range books {
		for activity.Reader.Busy() {
			time.Sleep(time.Second)
		}

		hash, err := a.hashArchive(book)
		if err == nil {
			err = database.SaveFileHash(ctx, a.db, book, hash)
		}

		if err != nil {
			log.Printf("Compare %q: %v", book.RelativePath, err)

			c.mu.Lock()
			if c.unreadable == nil {
				c.unreadable = make(map[string]int64)
			}
			c.unreadable[book.ID] = book.Modified
			c.mu.Unlock()
		}
	}
}

// hashArchive reads a whole comic, which must not change meanwhile.
func (a *API) hashArchive(book database.BookRecord) (string, error) {
	source, err := librarysecurity.AuthorizeArchive(a.db, book)
	if err != nil {
		return "", err
	}

	file, err := os.Open(source.Path)
	if err != nil {
		return "", err
	}

	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}

	if err := librarysecurity.ValidateArchiveSource(source.Path, book.Modified, book.Size); err != nil {
		return "", err
	}

	return hex.EncodeToString(hash.Sum(nil)), nil
}

// duplicates lists comics that exist more than once. Only administrators
// get here, see auth_http.go.
func (a *API) duplicates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")

	result, err := a.findDuplicates(r)
	if err != nil {
		if r.Context().Err() == nil {
			log.Printf("Duplicates: %v", err)
		}
		writeError(w, 500, "Unable to look for duplicates")
		return
	}

	writeJSON(w, 200, result)
}

func (a *API) findDuplicates(r *http.Request) (duplicatesResult, error) {
	ctx := r.Context()
	result := duplicatesResult{Identical: [][]database.BookRecord{}, Different: [][]database.BookRecord{}}

	open, total, err := a.comparison.toCompare(ctx, a)
	if err != nil {
		return result, err
	}

	result.Pending, result.Total = len(open), total

	if len(open) > 0 {
		a.comparison.start(a)
		return result, nil
	}

	identical, err := database.IdenticalFiles(ctx, a.db)
	if err != nil {
		return result, err
	}

	issues, err := database.SameIssueFiles(ctx, a.db)
	if err != nil {
		return result, err
	}

	// Imports have their own list.
	imports, err := a.waitingImports(ctx)
	if err != nil {
		return result, err
	}

	left := make(map[string]bool)
	for _, i := range imports {
		left[i.Book.ID] = true
	}

	identical = without(identical, left)

	// One file stands for all with the same content.
	for _, group := range identical {
		for _, id := range group[1:] {
			left[id] = true
		}
	}

	different := without(issues, left)

	if result.Identical, err = a.bookGroups(r, identical); err != nil {
		return result, err
	}

	result.Different, err = a.bookGroups(r, different)

	return result, err
}

// without drops ids from the groups and then groups of a single book.
func without(groups [][]string, left map[string]bool) [][]string {
	var result [][]string

	for _, group := range groups {
		group = slices.DeleteFunc(slices.Clone(group), func(id string) bool { return left[id] })
		if len(group) > 1 {
			result = append(result, group)
		}
	}

	return result
}

func (a *API) bookGroups(r *http.Request, groups [][]string) ([][]database.BookRecord, error) {
	result := make([][]database.BookRecord, 0, len(groups))

	for _, ids := range groups {
		books := make([]database.BookRecord, 0, len(ids))

		for _, id := range ids {
			book, err := database.GetBookForUser(userID(r), a.db, id)
			if err != nil {
				return nil, err
			}

			books = append(books, book)
		}

		result = append(result, books)
	}

	slices.SortFunc(result, func(a, b []database.BookRecord) int {
		return strings.Compare(a[0].RelativePath, b[0].RelativePath)
	})

	return result, nil
}

// sameFile is true for two paths to one file, where deleting a "copy"
// would delete the comic itself.
func sameFile(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}

	second, err := os.Stat(b)

	return err == nil && os.SameFile(first, second)
}
