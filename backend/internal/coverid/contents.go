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
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/disintegration/imaging"

	"hermes/internal/archive"
	"hermes/internal/database"
	"hermes/internal/librarysecurity"
	"hermes/internal/offline"
)

const (
	// Raise contentsAlgorithm to read all contents again.
	contentsAlgorithm = "4"

	// printedSource marks originals read from the pages of a comic.
	printedSource = "Printed contents page"

	// The contents page follows the cover, sometimes after an
	// alternate cover or an advertisement. Translations often print
	// the US copyright notice later or on the last pages, where they
	// also advertise other issues.
	contentsPages     = 8
	contentsLastPages = 4

	maxPageBytes  = 64 << 20
	maxPagePixels = 60_000_000
	pageTimeout   = 3 * time.Minute
)

var namedRange = regexp.MustCompile(`#?(\d{1,4})\s*-\s*#?(\d{1,4})`)

// textReader turns a page into text. Nil disables reading.
type textReader func(ctx context.Context, page []byte) (string, error)

// newTextReader uses Tesseract if it is installed.
func newTextReader() textReader {
	program, err := exec.LookPath("tesseract")
	if err != nil {
		return nil
	}

	return func(ctx context.Context, page []byte) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, pageTimeout)
		defer cancel()

		var result strings.Builder

		// Mode 3 keeps lines together, mode 11 finds scattered text.
		for _, mode := range []string{"3", "11"} {
			command := exec.CommandContext(ctx, program, "stdin", "stdout", "-l", "deu", "--psm", mode)
			command.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
			command.Stdin = bytes.NewReader(page)

			output, err := command.Output()
			if err != nil {
				return "", fmt.Errorf("read page text: %w", err)
			}

			result.Write(output)
			result.WriteByte('\n')
		}

		return result.String(), nil
	}
}

// contentsVersion changes when text reading becomes available.
func (w *Worker) contentsVersion() string {
	return contentsAlgorithm + ":" + strconv.FormatBool(w.read != nil) + ":" + w.provider.Snapshot
}

// linkNext finds the original issues in the next translated comic
// or collection, so that reading orders and realities know them.
func (w *Worker) linkNext(ctx context.Context) error {
	book, issueID, err := database.NextBookForContents(ctx, w.db, w.contentsVersion())
	if err != nil {
		return err
	}

	w.control.set(StateReading, book.RelativePath, "", 0)

	issues, source, err := w.originalIssues(ctx, book, issueID)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	forgotten := false

	if err != nil {
		// A damaged archive must not stop the others.
		log.Printf("Original issues of %q: %v", book.RelativePath, err)
	} else {
		// An earlier reading of the pages may have been wrong.
		if forgotten, err = database.ForgetCollectedEdition(ctx, w.db, book.ID, printedSource, issues); err != nil {
			return err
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
			log.Printf("Original issues of %q: %s", book.RelativePath, describeIssues(issues))

			if err := database.ForgetBookDetails(ctx, w.db, book.ID); err != nil {
				return err
			}
		}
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
// the year is the start of the series.
func (w *Worker) namedIssues(ctx context.Context, name string) ([]database.CollectedIssue, error) {
	name = cleanName(name)

	match := namedRange.FindStringSubmatchIndex(name)
	if match == nil {
		return nil, nil
	}

	first, _ := strconv.Atoi(name[match[2]:match[3]])
	last, _ := strconv.Atoi(name[match[4]:match[5]])

	start := 0
	if year := yearPattern.FindStringSubmatch(name[match[1]:]); year != nil {
		start, _ = strconv.Atoi(year[1])
	}

	title := volumePattern.ReplaceAllString(name[:match[0]], " ")

	return w.provider.IssueRange(ctx, title, start, first, last)
}

// printedIssues reads the original issues from the first and the last
// pages of a comic.
func (w *Worker) printedIssues(ctx context.Context, book database.BookRecord) ([]database.CollectedIssue, error) {
	book, err := database.GetBook(w.db, book.ID)
	if err != nil {
		return nil, err
	}

	source, err := librarysecurity.AuthorizeArchive(w.db, book)
	if err != nil {
		return nil, err
	}

	comic, err := archive.OpenAuthorized(archive.AuthorizedSource{
		Path: source.Path, RootPath: source.RootPath, LibraryID: source.LibraryID,
	}, book.Size, book.Modified)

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

	return printedOriginals(ctx, w.provider, order, func(i int) (string, error) {
		// A damaged page does not rule out the next one.
		page, err := grayPage(comic, i)
		if err != nil {
			return "", nil
		}

		return w.read(ctx, page)
	})
}

// printedOriginals finds the originals in the text of the pages in
// order. The copyright notice lists all originals, so it decides,
// wherever it is printed. Contents are read only on the first pages,
// since the last pages advertise other issues.
func printedOriginals(
	ctx context.Context,
	provider *offline.Provider,
	pages []int,
	read func(page int) (string, error),
) ([]database.CollectedIssue, error) {
	var contents []string

	for _, i := range pages {
		text, err := read(i)
		if err != nil {
			return nil, err
		}

		issues, err := provider.FindPublishedIn(ctx, text)
		if err != nil || len(issues) > 0 {
			return issues, err
		}

		if i <= contentsPages {
			contents = append(contents, text)
		}
	}

	for _, text := range contents {
		issues, err := provider.FindOriginals(ctx, text)
		if err != nil || len(issues) > 0 {
			return issues, err
		}
	}

	return nil, nil
}

// grayPage prepares a page for text recognition, which misses
// coloured text on coloured ground, light text on dark ground and
// small print.
func grayPage(comic archive.Book, index int) ([]byte, error) {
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
