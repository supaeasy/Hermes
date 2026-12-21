package archive

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

// MaxComicInfoSize limits metadata decompression to one MiB
// to protect against unexpectedly large XML entries.
const MaxComicInfoSize = 1024 * 1024

// ErrComicInfoNotFound indicates that an archive does not
// contain an eligible ComicInfo.xml metadata entry.
var ErrComicInfoNotFound = errors.New("ComicInfo.xml not found")

// ErrComicInfoTooLarge indicates that an embedded metadata
// entry exceeds the configured decompression limit.
var ErrComicInfoTooLarge = errors.New("ComicInfo.xml exceeds size limit")

// ErrAmbiguousComicInfo indicates that multiple metadata
// entries have the same selection priority.
var ErrAmbiguousComicInfo = errors.New("ambiguous ComicInfo.xml entries")

// ReadComicInfo detects the archive format and reads its
// embedded ComicInfo.xml without extracting files to disk.
//
// Missing metadata returns ErrComicInfoNotFound.
// The original archive is never modified.
func ReadComicInfo(filename string) ([]byte, error) {
	format, err := DetectFormat(filename)
	if err != nil {
		return nil, err
	}

	switch format {
	case "cbz":
		return readCBZComicInfo(filename)

	case "cbr":
		return readCBRComicInfo(filename)

	case "pdf":
		return nil, ErrComicInfoNotFound

	default:
		return nil, fmt.Errorf("unsupported metadata archive format")
	}
}

// comicInfoPriority identifies eligible metadata entries.
//
// Root-level metadata receives priority one. Nested metadata
// receives priority two. Hidden directories and macOS metadata
// are excluded. Zero indicates an ineligible entry.
func comicInfoPriority(name string) int {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(name, "./")

	parts := strings.Split(name, "/")

	for _, part := range parts {
		if part == "" ||
			strings.HasPrefix(part, ".") ||
			strings.EqualFold(part, "__MACOSX") {
			return 0
		}
	}

	if !strings.EqualFold(path.Base(name), "ComicInfo.xml") {
		return 0
	}

	if len(parts) == 1 {
		return 1
	}

	return 2
}

// selectComicInfo chooses the highest-priority metadata entry.
//
// Multiple entries at the highest available priority are
// rejected rather than silently selecting unrelated metadata.
func selectComicInfo(names []string) (int, error) {
	selected := -1
	bestPriority := 0
	ambiguous := false

	for index, name := range names {
		priority := comicInfoPriority(name)

		if priority == 0 {
			continue
		}

		if selected == -1 || priority < bestPriority {
			selected = index
			bestPriority = priority
			ambiguous = false
			continue
		}

		if priority == bestPriority {
			ambiguous = true
		}
	}

	if selected == -1 {
		return -1, ErrComicInfoNotFound
	}

	if ambiguous {
		return -1, ErrAmbiguousComicInfo
	}

	return selected, nil
}

// readBoundedComicInfo reads metadata while enforcing the
// maximum decompressed XML size independently of archive headers.
func readBoundedComicInfo(reader io.Reader) ([]byte, error) {
	data, err := io.ReadAll(
		io.LimitReader(reader, MaxComicInfoSize+1),
	)

	if err != nil {
		return nil, err
	}

	if len(data) > MaxComicInfoSize {
		return nil, ErrComicInfoTooLarge
	}

	return data, nil
}

// readCBZComicInfo locates and decompresses only the selected
// XML entry from a ZIP-based comic archive.
func readCBZComicInfo(filename string) ([]byte, error) {
	reader, err := openBoundedZIP(filename)
	if err != nil {
		return nil, err
	}

	defer reader.Close()

	return readCBZComicInfoReader(reader)
}

func readCBZComicInfoReader(
	reader *boundedZIPReader,
) ([]byte, error) {

	names := make([]string, len(reader.File))

	for index, file := range reader.File {
		if !file.FileInfo().IsDir() {
			names[index] = file.Name
		}
	}

	index, err := selectComicInfo(names)
	if err != nil {
		return nil, err
	}

	file := reader.File[index]

	if file.UncompressedSize64 > MaxComicInfoSize {
		return nil, ErrComicInfoTooLarge
	}

	stream, err := file.Open()
	if err != nil {
		return nil, err
	}

	defer stream.Close()

	return readBoundedComicInfo(stream)
}

// readCBRComicInfo locates embedded metadata in a RAR archive.
//
// Non-solid entries support direct access. Solid entries
// require sequential traversal to reach the selected entry.
func readCBRComicInfo(filename string) ([]byte, error) {
	return readCBRComicInfoFilesystem(filename, nil)
}

func readCBRComicInfoFilesystem(
	filename string,
	filesystem fs.FS,
) ([]byte, error) {
	files, err := listCBRFilesWithFilesystem(
		filename, nil, filesystem,
	)
	if err != nil {
		return nil, err
	}

	names := make([]string, len(files))

	for index, file := range files {
		if !file.IsDir {
			names[index] = file.Name
		}
	}

	index, err := selectComicInfo(names)
	if err != nil {
		return nil, err
	}

	file := files[index]

	if !file.Solid {
		stream, err := file.Open()
		if err != nil {
			return nil, err
		}

		defer stream.Close()

		return readBoundedComicInfo(stream)
	}

	release, err := acquireSolidRAR()
	if err != nil {
		return nil, err
	}

	defer release()

	var opts []rardecode.Option

	if filesystem != nil {
		opts = append(
			opts,
			rardecode.FileSystem(filesystem),
		)
	}

	reader, err := rardecode.OpenReader(filename, opts...)
	if err != nil {
		return nil, err
	}

	defer reader.Close()

	for {
		header, err := reader.Next()

		if errors.Is(err, io.EOF) {
			return nil, ErrComicInfoNotFound
		}

		if err != nil {
			return nil, err
		}

		if !header.IsDir && header.Name == file.Name {
			return readBoundedComicInfo(reader)
		}
	}
}
