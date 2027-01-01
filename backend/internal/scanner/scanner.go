// Package scanner discovers supported library files without reading archive contents.
package scanner

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// Book describes a discovered file with root-relative identity, title, paths, extension, byte size and Unix-nanosecond modification time. Absolute path is not serialized.
type Book struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Path         string `json:"-"`
	RelativePath string `json:"relativePath"`
	Format       string `json:"format"`
	Size         int64  `json:"size"`
	Modified     int64  `json:"modified"`
}

// Scan recursively discovers regular CBZ, CBR and PDF files without opening archive contents. Skips symlinks and hashes slash-normalized relative paths, so IDs are root-relative and change on rename. Returns an error rather than partial results if traversal fails.
// ProcessedFolder in a library root holds original files that versions
// before 0.35 kept when organizing. They are not part of the library.
const ProcessedFolder = "processed"

func Scan(root string) ([]Book, error) {
	if strings.TrimSpace(root) == "" {
		return nil, fmt.Errorf("scanner root is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	books := make([]Book, 0)

	err = filepath.WalkDir(root, func(
		filename string,
		entry fs.DirEntry,
		walkErr error,
	) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}

		if entry.IsDir() {
			if entry.Name() == ProcessedFolder && filepath.Dir(filename) == root {
				return filepath.SkipDir
			}

			return nil
		}

		ext := strings.ToLower(filepath.Ext(filename))

		if ext != ".cbz" && ext != ".cbr" && ext != ".pdf" {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		if !info.Mode().IsRegular() {
			return nil
		}

		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}

		relative = filepath.ToSlash(relative)

		hash := sha256.Sum256([]byte(relative))
		id := hex.EncodeToString(hash[:])

		books = append(books, Book{
			ID:           id,
			Title:        strings.TrimSuffix(entry.Name(), filepath.Ext(filename)),
			Path:         filename,
			RelativePath: relative,
			Format:       strings.TrimPrefix(ext, "."),
			Size:         info.Size(),
			Modified:     info.ModTime().UnixNano(),
		})

		return nil
	})

	if err != nil {
		return nil, err
	}

	return books, nil
}
