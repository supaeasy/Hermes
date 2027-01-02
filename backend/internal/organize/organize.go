// Package organize moves identified comics from the inbox, the
// library root, into the Library folder. Comics that are already there
// wait in the inbox for a decision. Nothing is ever copied or deleted.
package organize

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"hermes/internal/activity"
	"hermes/internal/database"
	"hermes/internal/metadata"
	"hermes/internal/scanner"
	"hermes/internal/thumbnail"
)

const (
	idleInterval = 5 * time.Minute
	busyInterval = 10 * time.Second
	maxNameRunes = 120
)

var (
	unsafeName   = strings.NewReplacer("/", "-", "\\", "-", "*", "", "?", "", "\"", "'", "<", "", ">", "", "|", "-")
	leadingDigit = regexp.MustCompile(`^(\d+)(.*)$`)
	numberedName = regexp.MustCompile(` \(\d+\)$`)
)

// Run sorts the comics of all comic libraries until cancellation.
func Run(ctx context.Context, db *sql.DB) {
	problems := make(map[string]string)
	waiting := make(map[string]int)

	for ctx.Err() == nil {
		wait := idleInterval

		libraries, err := comicLibraries(db)
		if err != nil {
			log.Printf("Organizing: %v", err)
		}

		for _, library := range libraries {
			ready, imports, err := plan(ctx, db, library)
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("Organizing: %v", err)
				}
				continue
			}

			if len(imports) != waiting[library.ID] {
				waiting[library.ID] = len(imports)
				log.Printf("Organizing: %d new comics are already in the library and wait for a decision", len(imports))
			}

			if !sortReady(ctx, db, library, ready, problems) {
				wait = busyInterval
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// sortReady sorts the ready comics of a library. It visits each one once, not
// the whole list per comic. A comic that fails is tried again in the next
// pass; problems keeps the log from repeating the reason. It returns false if
// other work has to finish first.
func sortReady(
	ctx context.Context,
	db *sql.DB,
	library database.Library,
	ready map[string]bool,
	problems map[string]string,
) bool {
	for after := ""; ctx.Err() == nil; {
		handled, err := next(ctx, db, library, after,
			func(c database.OrganizeCandidate) bool { return ready[c.ID] })

		if errors.Is(err, errBusy) {
			return false
		}

		key := library.ID + "/" + handled

		if err == nil || errors.Is(err, sql.ErrNoRows) {
			delete(problems, key)
		} else if problems[key] != err.Error() {
			problems[key] = err.Error()
			log.Printf("Organizing: %v", err)
		}

		if handled == "" {
			break
		}

		after = handled
	}

	return true
}

var errBusy = errors.New("background work in progress")

func comicLibraries(db *sql.DB) ([]database.Library, error) {
	libraries, err := database.ListLibraries(db)

	return slices.DeleteFunc(libraries, func(library database.Library) bool {
		return library.RootPath == "" || (library.Type != "comics" && library.Type != "mixed")
	}), err
}

// Import is an identified comic in the inbox whose issue the library
// already holds, as the books with the ids Existing.
type Import struct {
	Book     database.OrganizeCandidate
	Existing []string
	library  database.Library
}

// Waiting lists the imports an administrator has to decide on.
func Waiting(ctx context.Context, db *sql.DB) ([]Import, error) {
	libraries, err := comicLibraries(db)
	if err != nil {
		return nil, err
	}

	var result []Import

	for _, library := range libraries {
		_, imports, err := plan(ctx, db, library)
		if err != nil {
			return nil, err
		}

		result = append(result, imports...)
	}

	return result, nil
}

// Accept moves an import into the Library folder, next to an existing comic
// of the same name. The caller holds the scan lock.
func Accept(ctx context.Context, db *sql.DB, i Import) error {
	return organize(ctx, db, i.library.ID, i.library.RootPath, i.Book)
}

// plan tells the comics to move from the imports that have to wait. Of
// several new files of one issue the first one moves.
func plan(ctx context.Context, db *sql.DB, library database.Library) (map[string]bool, []Import, error) {
	var found []database.OrganizeCandidate

	_, err := database.NextOrganizeCandidate(ctx, db, library.ID, metadata.ParserVersion, "",
		func(c database.OrganizeCandidate) bool {
			if unsettled(c) {
				found = append(found, c)
			}
			return false
		})
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}

	ready := make(map[string]bool)
	if len(found) == 0 {
		return ready, nil, nil
	}

	issues, err := database.SameIssueFiles(ctx, db)
	if err != nil {
		return nil, nil, err
	}

	filed, err := database.OrganizedBooks(ctx, db, library.ID)
	if err != nil {
		return nil, nil, err
	}

	versions := make(map[string][]string)
	for _, group := range issues {
		for _, id := range group {
			versions[id] = group
		}
	}

	places := make(map[string]string)
	for id, relative := range filed {
		places[relative] = id
	}

	// A file deleted outside of Hermes is no longer there.
	taken := func(id string) bool {
		if ready[id] {
			return true
		}

		relative, ok := filed[id]
		if !ok {
			return false
		}

		_, err := os.Stat(filepath.Join(library.RootPath, filepath.FromSlash(relative)))

		return err == nil
	}

	var imports []Import

	for _, c := range found {
		var existing []string

		if !inLibrary(c.RelativePath) {
			for _, id := range versions[c.ID] {
				if id != c.ID && taken(id) {
					existing = append(existing, id)
				}
			}
		}

		// Comics without a number have no versions, only the same name.
		target, _ := Target(c)
		if id := places[target]; !inLibrary(c.RelativePath) && len(existing) == 0 && id != "" && taken(id) {
			existing = append(existing, id)
		}

		if len(existing) > 0 {
			imports = append(imports, Import{Book: c, Existing: existing, library: library})
			continue
		}

		ready[c.ID] = true
		if target != "" {
			places[target] = c.ID
		}
	}

	return ready, imports, nil
}

// next sorts the first comic after the relative path after that want
// accepts. It returns the former relative path of the comic it handled.
func next(
	ctx context.Context,
	db *sql.DB,
	library database.Library,
	after string,
	want func(database.OrganizeCandidate) bool,
) (string, error) {
	if activity.Reader.Busy() || !activity.Background.TryBeginMetadata() {
		return "", errBusy
	}

	defer activity.Background.EndMetadata()

	var handled string

	err := database.WithScanLock(func() error {
		c, err := database.NextOrganizeCandidate(ctx, db, library.ID, metadata.ParserVersion, after, want)
		if err != nil {
			return err
		}

		handled = c.RelativePath

		if err := organize(ctx, db, library.ID, library.RootPath, c); err != nil {
			return fmt.Errorf("%s: %w", c.RelativePath, err)
		}

		return nil
	})

	return handled, err
}

// unsettled is true for comics in the inbox and for comics whose place
// in the Library folder changed, for example after a correction.
func unsettled(c database.OrganizeCandidate) bool {
	if !inLibrary(c.RelativePath) {
		return true
	}

	target, ok := Target(c)
	if !ok {
		return false
	}

	// "Flash #005 (2).cbr" is where a second comic of that name belongs.
	current := strings.TrimSuffix(c.RelativePath, path.Ext(c.RelativePath))
	stem := strings.TrimSuffix(target, path.Ext(target))

	return current != stem && numberedName.ReplaceAllString(current, "") != stem
}

func inLibrary(relative string) bool {
	return strings.HasPrefix(relative, database.OrganizedFolder+"/")
}

// organize moves one comic to its place in the Library folder.
func organize(ctx context.Context, db *sql.DB, libraryID, root string, c database.OrganizeCandidate) error {
	source := filepath.Join(root, filepath.FromSlash(c.RelativePath))
	if filepath.Clean(c.Path) != filepath.Clean(source) {
		return errors.New("path outside the library")
	}

	info, err := os.Stat(source)
	if err != nil {
		return err
	}

	// A changed file is read again before it is sorted.
	if info.Size() != c.Size || info.ModTime().UnixNano() != c.Modified {
		return errors.New("file changed since it was read")
	}

	relative, ok := Target(c)
	if !ok {
		return errors.New("no name")
	}

	relative, err = place(root, source, relative)
	if err != nil {
		return err
	}

	newID := scanner.BookID(libraryID, relative)
	title := strings.TrimSuffix(path.Base(relative), path.Ext(relative))
	absolute := filepath.Join(root, filepath.FromSlash(relative))

	// A comic whose file was deleted left its name behind. The new
	// file takes over its progress and corrections.
	known, err := database.BookExists(ctx, db, newID)
	if known {
		err = database.DeleteVersion(ctx, db, newID, c.ID)
	}

	if err == nil {
		err = database.MoveBook(ctx, db, c.ID, newID, absolute, relative, title)
	}

	if err != nil {
		_ = os.Rename(absolute, source)
		return err
	}

	// The cover belongs to the new identity now.
	_ = os.Rename(
		thumbnail.CoverPath(c.ID, c.Modified, c.Size),
		thumbnail.CoverPath(newID, c.Modified, c.Size),
	)

	removeEmptyFolders(root, filepath.Dir(source))
	log.Printf("Moved %q to %q", c.RelativePath, relative)

	return nil
}

// Target returns the place of a comic in the Library folder, such as
// "Library/Panini Deutschland/Flash (2012)/Flash #005 (2013).cbr".
func Target(c database.OrganizeCandidate) (string, bool) {
	series, number, publisher, start := c.Series, c.Number, c.Publisher, c.StartYear
	file := ""

	switch {
	case series == "" && c.Original != nil:
		// Collections stand next to the series they collect.
		series, publisher, start = c.Original.Series, c.Original.Publisher, c.Original.StartYear
		file = c.Title
	case series == "":
		return "", false
	case number != "":
		file = series + " #" + padNumber(number)
	case c.Own:
		file = c.Title
	default:
		file = series
	}

	if c.Series != "" && c.Year != nil {
		file += " (" + strconv.Itoa(*c.Year) + ")"
	}

	folder := series
	if start != nil {
		folder += " (" + strconv.Itoa(*start) + ")"
	}

	if publisher == "" {
		publisher = "Ohne Verlag"
	}

	parts := []string{clean(publisher), clean(folder), clean(file)}
	for _, part := range parts {
		if part == "" {
			return "", false
		}
	}

	return path.Join(database.OrganizedFolder, parts[0], parts[1], parts[2]+"."+strings.ToLower(c.Format)), true
}

// padNumber lets file browsers sort issues: "5" becomes "005".
func padNumber(number string) string {
	match := leadingDigit.FindStringSubmatch(number)
	if match == nil || len(match[1]) >= 3 {
		return number
	}

	return strings.Repeat("0", 3-len(match[1])) + match[1] + match[2]
}

// clean turns a title into a safe file or folder name.
func clean(name string) string {
	name = strings.ReplaceAll(name, ": ", " - ")
	name = strings.ReplaceAll(name, ":", "-")
	name = unsafeName.Replace(name)
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)

	name = strings.Join(strings.Fields(name), " ")

	if runes := []rune(name); len(runes) > maxNameRunes {
		name = string(runes[:maxNameRunes])
	}

	// Names such as "." or ".." are not names.
	return strings.Trim(name, ". -")
}

// place moves the file into the Library folder. Another file of the same
// name stays, and this one gets a number.
func place(root, source, relative string) (string, error) {
	base := strings.TrimSuffix(relative, path.Ext(relative))

	for n := 1; n < 100; n++ {
		candidate := relative
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", base, n, path.Ext(relative))
		}

		target := filepath.Join(root, filepath.FromSlash(candidate))

		if _, err := os.Lstat(target); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
			return "", err
		}

		return candidate, os.Rename(source, target)
	}

	return "", errors.New("too many files of the same name")
}

// removeEmptyFolders removes folders the inbox no longer needs.
// os.Remove refuses folders that still contain anything.
func removeEmptyFolders(root, folder string) {
	root = filepath.Clean(root)

	for folder = filepath.Clean(folder); folder != root && strings.HasPrefix(folder, root+string(filepath.Separator)); folder = filepath.Dir(folder) {
		if os.Remove(folder) != nil {
			return
		}
	}
}
