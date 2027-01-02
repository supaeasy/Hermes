package archive

import (
	"fmt"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

// CBR represents a RAR-based comic archive with an indexed list
// of image entries and information about solid compression.
//
// Non-solid entries support direct access. Solid entries may
// require sequential decompression from the archive beginning.
type CBR struct {
	filesystem fs.FS

	filename string
	pages    []*rardecode.File
}

// OpenCBR lists RAR archive entries and builds a sorted page index.
//
// Supported image extensions are retained while directories,
// hidden files and macOS metadata entries are excluded.
// Returns an error if listing fails or no images are found.
func OpenCBR(filename string) (*CBR, error) {
	return OpenCBRWithFilesystem(filename, nil)
}

// OpenCBRWithFilesystem preserves restricted access during
// archive indexing and subsequent page extraction.
// The caller owns the supplied filesystem lifetime.
func OpenCBRWithFilesystem(
	filename string,
	filesystem fs.FS,
) (*CBR, error) {
	files, err := listCBRFilesWithFilesystem(
		filename, nil, filesystem,
	)
	if err != nil {
		return nil, err
	}

	book := &CBR{
		filename:   filename,
		filesystem: filesystem,
	}

	for _, file := range files {
		if file.IsDir {
			continue
		}

		name := strings.ReplaceAll(file.Name, "\\", "/")
		base := path.Base(name)

		if strings.HasPrefix(base, ".") ||
			strings.Contains(name, "__MACOSX/") {
			continue
		}

		switch strings.ToLower(path.Ext(name)) {
		case ".jpg", ".jpeg", ".png", ".webp",
			".gif", ".avif", ".bmp":

			if len(book.pages) >= MaxArchivePages {
				return nil, ErrArchivePageLimit
			}

			book.pages = append(book.pages, file)
		}
	}

	sort.SliceStable(book.pages, func(i, j int) bool {
		return naturalLess(
			book.pages[i].Name,
			book.pages[j].Name,
		)
	})

	if len(book.pages) == 0 {
		return nil, fmt.Errorf("no images found in CBR archive")
	}

	return book, nil
}

// PageCount returns the number of indexed comic pages.
func (c *CBR) PageCount() int {
	return len(c.pages)
}

// PageName returns the original RAR entry name for a page.
// Index is zero-based. Returns an error for an invalid index.
func (c *CBR) PageName(index int) (string, error) {
	if index < 0 || index >= len(c.pages) {
		return "", fmt.Errorf("page index out of range")
	}

	return c.pages[index].Name, nil
}

// OpenPage opens a readable stream for the requested comic page.
//
// Non-solid entries are opened directly. Solid entries are located
// by sequentially traversing the archive, which can increase
// access latency for pages located later in large archives.
//
// Index is zero-based. The caller must close the returned stream.
func (c *CBR) OpenPage(index int) (io.ReadCloser, error) {
	if index < 0 || index >= len(c.pages) {
		return nil, fmt.Errorf("page index out of range")
	}

	file := c.pages[index]

	if !file.Solid {
		stream, err := file.Open()

		if err != nil {
			return nil, err
		}

		return limitPageStream(stream), nil
	}

	release, err := acquireSolidRAR()
	if err != nil {
		return nil, err
	}

	transferred := false
	defer func() {
		if !transferred {
			release()
		}
	}()

	var opts []rardecode.Option

	if c.filesystem != nil {
		opts = append(
			opts,
			rardecode.FileSystem(c.filesystem),
		)
	}

	reader, err := rardecode.OpenReader(c.filename, opts...)
	if err != nil {
		return nil, err
	}

	for {
		header, err := reader.Next()
		if err != nil {
			reader.Close()

			if err == io.EOF {
				return nil, fmt.Errorf("page not found")
			}

			return nil, err
		}

		if !header.IsDir && header.Name == file.Name {
			transferred = true
			return &solidRARStream{
				ReadCloser: limitPageStream(reader),
				release:    release,
			}, nil
		}
	}
}

// Close satisfies the Book interface. CBR does not maintain
// a persistent open reader, so no cleanup is required here.
// Individual page streams must still be closed by their callers.
func (c *CBR) Close() error {
	return nil
}
