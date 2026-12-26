// Package organize sorts identified comics from the inbox, the
// library root, into the Library folder and keeps the original
// files in the processed folder. Nothing is ever deleted.
package organize

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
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
	failed := make(map[string]bool)

	for ctx.Err() == nil {
		wait := idleInterval

		libraries, err := database.ListLibraries(db)
		if err != nil {
			log.Printf("Organizing: %v", err)
		}

		for _, library := range libraries {
			if library.RootPath == "" || (library.Type != "comics" && library.Type != "mixed") {
				continue
			}

			// Each comic is visited once per pass, not the whole list per comic.
			for after := ""; ctx.Err() == nil; {
				handled, err := next(ctx, db, library.ID, library.RootPath, after, failed)

				if errors.Is(err, errBusy) {
					wait = busyInterval
					break
				}

				if err != nil && !errors.Is(err, sql.ErrNoRows) {
					log.Printf("Organizing: %v", err)
				}

				if handled == "" {
					break
				}

				after = handled
			}
		}

		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

var errBusy = errors.New("background work in progress")

// next sorts the first comic after the relative path after. It returns
// the former relative path of the comic it handled.
func next(ctx context.Context, db *sql.DB, libraryID, root, after string, failed map[string]bool) (string, error) {
	if activity.Reader.Busy() || !activity.Background.TryBeginMetadata() {
		return "", errBusy
	}

	defer activity.Background.EndMetadata()

	var handled string

	err := database.WithScanLock(func() error {
		c, err := database.NextOrganizeCandidate(ctx, db, libraryID, metadata.ParserVersion, after,
			func(c database.OrganizeCandidate) bool { return !failed[c.ID] && unsettled(c) })
		if err != nil {
			return err
		}

		handled = c.RelativePath

		if err := organize(ctx, db, libraryID, root, c); err != nil {
			// A broken file must not block the others until restart.
			failed[c.ID] = true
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

// organize places one comic in the Library folder and keeps the
// original in the processed folder. A comic already in the Library
// folder moves to its new place there.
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

	moving := inLibrary(c.RelativePath)

	relative, duplicate, err := place(root, source, relative, info, moving)
	if err != nil {
		return err
	}

	newID := scanner.BookID(libraryID, relative)
	known, available, err := database.BookExists(ctx, db, newID)
	if err != nil {
		return err
	}

	if duplicate && available {
		// The same comic is already in the library.
		if err := database.RetireBook(ctx, db, c.ID, newID); err != nil {
			return err
		}
	} else {
		title := strings.TrimSuffix(path.Base(relative), path.Ext(relative))
		absolute := filepath.Join(root, filepath.FromSlash(relative))

		// A comic whose file was deleted left its name behind. The new
		// file takes over its progress and corrections.
		if known {
			err = database.DeleteVersion(ctx, db, newID, c.ID)
		}

		if err == nil {
			err = database.MoveBook(ctx, db, c.ID, newID, absolute, relative, title)
		}

		if err != nil {
			// The next attempt must not take the link for a copy.
			if !duplicate && !moving {
				os.Remove(absolute)
			} else if !duplicate {
				_ = os.Rename(absolute, source)
			}

			return err
		}

		// The cover belongs to the new identity now.
		_ = os.Rename(
			thumbnail.CoverPath(c.ID, c.Modified, c.Size),
			thumbnail.CoverPath(newID, c.Modified, c.Size),
		)
	}

	processed := ""

	// A file moved within the Library folder has no original to keep.
	if !moving || duplicate {
		if processed, err = keep(root, source, c.RelativePath); err != nil {
			return fmt.Errorf("keep original: %w", err)
		}
	}

	removeEmptyFolders(root, filepath.Dir(source))

	switch {
	case moving && !duplicate:
		log.Printf("Moved %q to %q", c.RelativePath, relative)
	case duplicate:
		log.Printf("Organized copy of %q as %q, original in %q", c.RelativePath, relative, processed)
	default:
		log.Printf("Organized %q as %q, original in %q", c.RelativePath, relative, processed)
	}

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

// place links the file into the Library folder, or copies it where
// links are not possible. A file with the same content already there
// counts as placed. Another file of the same name gets a number.
func place(root, source, relative string, info os.FileInfo, move bool) (string, bool, error) {
	base := strings.TrimSuffix(relative, path.Ext(relative))

	for n := 1; n < 100; n++ {
		candidate := relative
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", base, n, path.Ext(relative))
		}

		target := filepath.Join(root, filepath.FromSlash(candidate))
		existing, err := os.Stat(target)

		if errors.Is(err, os.ErrNotExist) {
			if err := os.MkdirAll(filepath.Dir(target), 0o775); err != nil {
				return "", false, err
			}

			if move {
				return candidate, false, os.Rename(source, target)
			}

			return candidate, false, link(source, target, info)
		}

		if err != nil {
			return "", false, err
		}

		same, err := sameContent(source, target, info, existing)
		if err != nil {
			return "", false, err
		}

		if same {
			return candidate, true, nil
		}
	}

	return "", false, errors.New("too many files of the same name")
}

// link shares the file data without using space. A copy must keep
// size and time, which identify the file in the database.
func link(source, target string, info os.FileInfo) error {
	if err := os.Link(source, target); err == nil {
		return nil
	}

	partial := target + ".part"

	if err := copyFile(source, partial); err != nil {
		os.Remove(partial)
		return err
	}

	if err := os.Chtimes(partial, info.ModTime(), info.ModTime()); err != nil {
		os.Remove(partial)
		return err
	}

	copied, err := os.Stat(partial)
	if err != nil || copied.Size() != info.Size() || !copied.ModTime().Equal(info.ModTime()) {
		os.Remove(partial)
		return errors.New("copy differs from the original")
	}

	return os.Rename(partial, target)
}

func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}

	defer in.Close()

	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o664)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}

	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}

	return out.Close()
}

func sameContent(source, target string, a, b os.FileInfo) (bool, error) {
	if os.SameFile(a, b) {
		return true, nil
	}

	if a.Size() != b.Size() {
		return false, nil
	}

	first, err := fileHash(source)
	if err != nil {
		return false, err
	}

	second, err := fileHash(target)

	return first == second, err
}

func fileHash(name string) ([sha256.Size]byte, error) {
	var sum [sha256.Size]byte

	file, err := os.Open(name)
	if err != nil {
		return sum, err
	}

	defer file.Close()

	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return sum, err
	}

	copy(sum[:], hash.Sum(nil))

	return sum, nil
}

// keep moves the original into the processed folder, in the same
// subfolder as before.
func keep(root, source, relative string) (string, error) {
	base := path.Join(database.ProcessedFolder, relative)
	stem := strings.TrimSuffix(base, path.Ext(base))

	for n := 1; n < 100; n++ {
		candidate := base
		if n > 1 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, n, path.Ext(base))
		}

		target := filepath.Join(root, filepath.FromSlash(candidate))

		if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
			continue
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
