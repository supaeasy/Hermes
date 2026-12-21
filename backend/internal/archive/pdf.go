package archive

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// pdfPageSize is the longer side of a rendered page in pixels,
// about the resolution of a scanned comic.
const pdfPageSize = "3000"

const pdfTimeout = time.Minute

// pdfRenders keeps page rendering from occupying every processor.
var pdfRenders = make(chan struct{}, max(1, min(4, runtime.NumCPU()-1)))

// PDF renders the pages of a PDF file as JPEG images with the
// Poppler programs pdfinfo and pdftoppm.
type PDF struct {
	file  *os.File
	pages int
}

// OpenPDFFile opens an already verified PDF handle.
// Ownership transfers to this function, including on error.
func OpenPDFFile(file *os.File) (*PDF, error) {
	book := &PDF{file: file}

	info, err := book.run("pdfinfo")
	if err != nil {
		file.Close()
		return nil, err
	}

	for line := range strings.Lines(string(info)) {
		if value, ok := strings.CutPrefix(line, "Pages:"); ok {
			book.pages, _ = strconv.Atoi(strings.TrimSpace(value))
		}
	}

	if book.pages < 1 {
		file.Close()
		return nil, fmt.Errorf("PDF contains no pages")
	}

	if book.pages > MaxArchivePages {
		file.Close()
		return nil, ErrArchivePageLimit
	}

	return book, nil
}

// PageCount returns the number of pages in the document.
func (p *PDF) PageCount() int {
	return p.pages
}

// PageName returns a generated name because PDF pages have none.
func (p *PDF) PageName(index int) (string, error) {
	if index < 0 || index >= p.pages {
		return "", fmt.Errorf("page out of range: %d", index)
	}

	return fmt.Sprintf("%05d.jpg", index+1), nil
}

// OpenPage renders one page. Index is zero-based.
func (p *PDF) OpenPage(index int) (io.ReadCloser, error) {
	if index < 0 || index >= p.pages {
		return nil, fmt.Errorf("page out of range: %d", index)
	}

	pdfRenders <- struct{}{}
	defer func() { <-pdfRenders }()

	page := strconv.Itoa(index + 1)

	data, err := p.run(
		"pdftoppm", "-f", page, "-l", page, "-singlefile", "-cropbox",
		"-scale-to", pdfPageSize, "-jpeg", "-jpegopt", "quality=90",
	)
	if err != nil {
		return nil, err
	}

	if len(data) == 0 {
		return nil, fmt.Errorf("PDF page %s could not be rendered", page)
	}

	return io.NopCloser(bytes.NewReader(data)), nil
}

// Close releases the file handle.
func (p *PDF) Close() error {
	return p.file.Close()
}

// run starts a Poppler program on the document and returns its output.
func (p *PDF) run(program string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), pdfTimeout)
	defer cancel()

	source := p.file.Name()
	var inherited []*os.File

	// The program reads the verified handle, not whatever is at the path now.
	if runtime.GOOS == "linux" {
		source = "/proc/self/fd/3"
		inherited = []*os.File{p.file}
	}

	command := exec.CommandContext(ctx, program, append(args, source)...)
	command.ExtraFiles = inherited

	var problem bytes.Buffer
	command.Stderr = &problem

	output, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}

	if err := command.Start(); err != nil {
		return nil, fmt.Errorf("PDF files need poppler-utils: %w", err)
	}

	data, readErr := io.ReadAll(io.LimitReader(output, MaxPageBytes+1))
	if int64(len(data)) > MaxPageBytes {
		cancel()
		readErr = ErrPageSizeLimit
	}

	if err := command.Wait(); err != nil && readErr == nil {
		message, _, _ := strings.Cut(strings.TrimSpace(problem.String()), "\n")
		return nil, fmt.Errorf("%s: %w: %s", program, err, message)
	}

	return data, readErr
}
