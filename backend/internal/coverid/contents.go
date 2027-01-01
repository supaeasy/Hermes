package coverid

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disintegration/imaging"

	"hermes/internal/archive"
	"hermes/internal/database"
	"hermes/internal/librarysecurity"
	"hermes/internal/offline"
)

const (
	// Raise contentsAlgorithm to read all contents again.
	contentsAlgorithm = "6"

	// printedSource marks originals read from the pages of a comic.
	printedSource = "Printed contents page"

	// The contents page follows the cover, sometimes after an
	// alternate cover or an advertisement. Translations often print
	// the US copyright notice later or on the last pages, where they
	// also advertise other issues.
	contentsPages     = 8
	contentsLastPages = 4

	// An issue has at least this many pages. A comic with fewer for
	// each issue that its notice names prints only parts of some.
	issuePages = 24

	maxPageBytes  = 64 << 20
	maxPagePixels = 60_000_000
	pageTimeout   = 3 * time.Minute
)

var namedRange = regexp.MustCompile(`#?(\d{1,4})\s*-\s*#?(\d{1,4})`)

// folderYear is the start year in a folder such as "JLA (1997)".
var folderYear = regexp.MustCompile(`\(((?:19|20)\d\d)\)$`)

// Mode 3 keeps lines together, mode 11 finds scattered text.
// A local threshold (Sauvola) reads dark print on coloured ground,
// but light pages worse.
var readingModes = [][]string{{"3"}, {"11"}, {"11", "-c", "thresholding_method=2"}}

// readings leaves half of the processor to other tasks.
var readings = make(chan struct{}, max(1, runtime.NumCPU()/2))

// textReader turns a page into text. Nil disables reading.
type textReader func(ctx context.Context, page []byte) (string, error)

// newTextReader uses Tesseract if it is installed.
func newTextReader() textReader {
	program, err := exec.LookPath("tesseract")
	if err != nil {
		return nil
	}

	return func(parent context.Context, page []byte) (string, error) {
		ctx, cancel := context.WithTimeout(parent, pageTimeout)
		defer cancel()

		texts := make([]string, len(readingModes))
		failed := make([]error, len(readingModes))
		var modes sync.WaitGroup

		for i, mode := range readingModes {
			modes.Go(func() {
				readings <- struct{}{}
				defer func() { <-readings }()

				args := append([]string{"stdin", "stdout", "-l", "deu", "--psm"}, mode...)
				command := exec.CommandContext(ctx, program, args...)
				command.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
				command.Stdin = bytes.NewReader(page)

				output, err := command.Output()
				if err != nil {
					failed[i] = fmt.Errorf("read page text: %w", err)
					return
				}

				texts[i] = string(output) + "\n"
			})
		}

		modes.Wait()

		// The time may be up for some modes only.
		text := strings.Join(texts, "")
		if text == "" || parent.Err() != nil {
			return "", errors.Join(failed...)
		}

		return text, nil
	}
}

// contentsVersion changes when text reading becomes available.
func (w *Worker) contentsVersion() string {
	return contentsAlgorithm + ":" + strconv.FormatBool(w.read != nil) + ":" + w.provider.Snapshot
}

// ownStories matches German series that reprint no US issues.
// shortcut: only the best known ones, others are marked by hand. Extend
// it when that becomes tedious; missing reprints in the catalog prove
// nothing, not even for Spawn.
var ownStories = regexp.MustCompile(`^(?:Lustiges? Taschenb|Fix und Foxi|Mosaik\b|Yps\b)`)

// linkNext finds the original issues in the next translated comic
// or collection, so that reading orders and realities know them.
func (w *Worker) linkNext(ctx context.Context) error {
	book, issueID, err := database.NextBookForContents(ctx, w.db, w.contentsVersion())
	if err != nil {
		return err
	}

	return w.linkBook(ctx, book, issueID)
}

// linkCollections looks up collections with unknown contents again. That
// takes no time, since only their names are read.
func (w *Worker) linkCollections(ctx context.Context) error {
	books, err := database.CollectionsWithoutContents(ctx, w.db)
	if err != nil {
		return err
	}

	for _, book := range books {
		if err := w.linkBook(ctx, book, 0); err != nil {
			return err
		}
	}

	return nil
}

func (w *Worker) linkBook(ctx context.Context, book database.BookRecord, issueID int64) error {
	// Reading takes minutes and would not replace issues entered by hand.
	if source, err := database.ContentsSource(ctx, w.db, book.ID); err != nil {
		return err
	} else if source == database.ManualContents {
		return database.SetContentsVersion(ctx, w.db, book.ID, w.contentsVersion())
	}

	if issue, err := w.provider.CandidateIssue(ctx, issueID); err == nil && ownStories.MatchString(issue.Series) {
		if marked, err := database.SetNoOriginals(ctx, w.db, book.ID); err != nil || marked {
			return err
		}
	}

	w.control.set(StateReading, book.RelativePath, "", 0)
	started := time.Now()

	issues, source, err := w.originalIssues(ctx, book, issueID)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	forgotten := false

	if err != nil {
		// A damaged archive must not stop the others.
		log.Printf("Original issues of %q: %v", book.RelativePath, err)
	} else {
		// An earlier reading of the pages may have been wrong, and one
		// of the catalog incomplete.
		for _, earlier := range slices.Compact([]string{printedSource, source}) {
			removed, err := database.ForgetCollectedEdition(ctx, w.db, book.ID, earlier, issues)
			if err != nil {
				return err
			}

			forgotten = forgotten || removed
		}

		if forgotten {
			log.Printf("Original issues of %q read again", book.RelativePath)
		}
	}

	if forgotten {
		if err := database.ForgetBookDetails(ctx, w.db, book.ID); err != nil {
			return err
		}
	}

	if len(issues) > 0 {
		err := database.SaveCollectedEditionIfAbsent(w.db, database.CollectedEdition{
			BookID: book.ID, Source: source, Reference: "file:" + book.RelativePath,
			SourceModified: book.Modified, SourceSize: book.Size, Issues: issues,
		})

		if err != nil && !errors.Is(err, database.ErrCollectedEditionExists) {
			log.Printf("Original issues of %q: %v", book.RelativePath, err)
		} else {
			log.Printf("Original issues of %q: %s (%s)", book.RelativePath, describeIssues(issues), time.Since(started).Round(time.Second))

			if err := database.ForgetBookDetails(ctx, w.db, book.ID); err != nil {
				return err
			}
		}
	} else if err == nil {
		// Reading takes minutes, so the log shows that it went on.
		log.Printf("Original issues of %q: none found (%s)", book.RelativePath, time.Since(started).Round(time.Second))
	}

	return database.SetContentsVersion(ctx, w.db, book.ID, w.contentsVersion())
}

func describeIssues(issues []database.CollectedIssue) string {
	names := make([]string, len(issues))
	for i, issue := range issues {
		names[i] = issue.Comic.Series + " #" + issue.Comic.Number
	}

	return strings.Join(names, ", ")
}

func (w *Worker) originalIssues(
	ctx context.Context,
	book database.BookRecord,
	issueID int64,
) ([]database.CollectedIssue, string, error) {
	if issueID == 0 {
		issues, err := w.namedIssues(ctx, book.RelativePath)
		return issues, "File name", err
	}

	issues, _, err := w.provider.ReprintedIssues(ctx, issueID)
	if err != nil || len(issues) > 0 || w.read == nil {
		return issues, "Grand Comics Database " + w.provider.Snapshot, err
	}

	issues, err = w.printedIssues(ctx, book)

	return issues, printedSource, err
}

// namedIssues reads names such as "JLA 11-15 (1997) (TPB)", where
// the year is the start of the series. Organizing moves the year from
// the name to the folder. The name may list other issues before and
// after the range.
func (w *Worker) namedIssues(ctx context.Context, relativePath string) ([]database.CollectedIssue, error) {
	name := cleanName(relativePath)

	match := namedRange.FindStringSubmatchIndex(name)
	if match == nil {
		return nil, nil
	}

	first, _ := strconv.Atoi(name[match[2]:match[3]])
	last, _ := strconv.Atoi(name[match[4]:match[5]])

	start := 0
	if year := yearPattern.FindStringSubmatch(name[match[1]:]); year != nil {
		start, _ = strconv.Atoi(year[1])
	} else if year := folderYear.FindStringSubmatch(path.Dir(relativePath)); year != nil {
		start, _ = strconv.Atoi(year[1])
	}

	plain := func(text string) string {
		return volumePattern.ReplaceAllString(annotationPattern.ReplaceAllString(text, " "), " ")
	}

	issues, err := w.provider.IssueRange(ctx, volumePattern.ReplaceAllString(name[:match[0]], " "), start, first, last)
	if err != nil || len(issues) == 0 {
		return nil, err
	}

	// The last name before the range is its title.
	before, err := w.provider.ListedIssues(ctx, plain(name[:max(0, strings.LastIndexAny(name[:match[0]], ",+"))]), issues)
	if err != nil {
		return nil, err
	}

	after, err := w.provider.ListedIssues(ctx, plain(name[match[1]:]), issues)

	return addMissing(addMissing(before, issues), after), err
}

// openArchive opens a comic for reading its pages.
func (w *Worker) openArchive(book database.BookRecord) (archive.Book, error) {
	book, err := database.GetBook(w.db, book.ID)
	if err != nil {
		return nil, err
	}

	source, err := librarysecurity.AuthorizeArchive(w.db, book)
	if err != nil {
		return nil, err
	}

	return archive.OpenAuthorized(archive.AuthorizedSource{
		Path: source.Path, RootPath: source.RootPath, LibraryID: source.LibraryID,
	}, book.Size, book.Modified)
}

// printedIssues reads the original issues from the first and the last
// pages of a comic.
func (w *Worker) printedIssues(ctx context.Context, book database.BookRecord) ([]database.CollectedIssue, error) {
	comic, err := w.openArchive(book)
	if err != nil {
		return nil, err
	}

	defer comic.Close()

	pages := comic.PageCount()
	var order []int
	for i := 1; i <= contentsPages && i < pages; i++ {
		order = append(order, i)
	}
	for i := max(contentsPages+1, pages-contentsLastPages); i < pages; i++ {
		order = append(order, i)
	}

	read := 0

	return printedOriginals(ctx, w.provider, pages, order, func(i int) (string, error) {
		read++
		w.control.set(StateReading, book.RelativePath, fmt.Sprintf("Reading page %d of at most %d", read, len(order)), 0)

		// A damaged page does not rule out the next one.
		page, err := grayPage(comic, i)
		if err != nil {
			return "", nil
		}

		return w.read(ctx, page)
	})
}

// addMissing appends the issues that are not in the list yet.
func addMissing(issues, more []database.CollectedIssue) []database.CollectedIssue {
	for _, issue := range more {
		if !slices.ContainsFunc(issues, func(known database.CollectedIssue) bool {
			return known.Comic.Series == issue.Comic.Series &&
				known.Comic.Number == issue.Comic.Number &&
				*known.Comic.StartYear == *issue.Comic.StartYear
		}) {
			issues = append(issues, issue)
		}
	}

	return issues
}

// printedOriginals finds the originals in the text of the pages in
// order. The copyright notice lists all originals, so it decides,
// wherever it is printed. Contents are read only on the first pages,
// since the last pages advertise other issues. A table of contents with
// the date of each issue saves reading the remaining pages. It also tells
// whole issues from previews, which the notice names as well.
func printedOriginals(
	ctx context.Context,
	provider *offline.Provider,
	count int,
	pages []int,
	read func(page int) (string, error),
) ([]database.CollectedIssue, error) {
	var contents []database.CollectedIssue
	var failed error

	for _, i := range pages {
		text, err := read(i)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if err != nil {
			// The other pages may still name the originals.
			failed = err
			continue
		}

		issues, complete, err := provider.FindPublishedIn(ctx, text)
		previews := count < issuePages*len(issues)

		if err != nil || complete && !previews {
			return issues, err
		}

		if i <= contentsPages && (len(issues) > 0 || len(contents) == 0) {
			all, dated, table, err := provider.FindOriginals(ctx, text)
			if err != nil {
				return nil, err
			}

			if previews && table && len(dated) < len(issues) {
				return dated, nil
			}

			// The contents fill the gaps of a misread notice.
			if len(issues) > 0 && !complete {
				issues = addMissing(issues, dated)
			}

			if len(issues) > 0 {
				return issues, nil
			}

			if table {
				return all, nil
			}

			contents = all
		}

		if len(issues) > 0 {
			return issues, nil
		}
	}

	if len(contents) > 0 {
		return contents, nil
	}

	return nil, failed
}

// decodePage reads one page of a comic.
func decodePage(comic archive.Book, index int) (image.Image, error) {
	reader, err := comic.OpenPage(index)
	if err != nil {
		return nil, err
	}

	defer reader.Close()

	data, err := io.ReadAll(io.LimitReader(reader, maxPageBytes+1))
	if err != nil {
		return nil, err
	}

	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	if len(data) > maxPageBytes || config.Width*config.Height > maxPagePixels {
		return nil, errors.New("page too large")
	}

	img, _, err := image.Decode(bytes.NewReader(data))

	return img, err
}

// grayPage prepares a page for text recognition, which misses
// coloured text on coloured ground, light text on dark ground and
// small print.
func grayPage(comic archive.Book, index int) ([]byte, error) {
	img, err := decodePage(comic, index)
	if err != nil {
		return nil, err
	}

	gray := imaging.Grayscale(img)

	if darkPage(gray) {
		gray = imaging.Invert(gray)
	}

	// Copyright notices are printed too small for recognition.
	if bounds := gray.Bounds(); bounds.Dx() < 2400 && 4*bounds.Dx()*bounds.Dy() <= maxPagePixels {
		gray = imaging.Resize(gray, 2*bounds.Dx(), 0, imaging.Lanczos)
	}

	var result bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}

	if err := encoder.Encode(&result, gray); err != nil {
		return nil, err
	}

	return result.Bytes(), nil
}

// darkPage reports whether most of a gray page is dark.
func darkPage(page *image.NRGBA) bool {
	var sum, count int

	for i := 0; i < len(page.Pix); i += 4 * 16 {
		sum += int(page.Pix[i])
		count++
	}

	return count > 0 && sum/count < 100
}
