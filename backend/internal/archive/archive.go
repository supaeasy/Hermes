// Package archive provides a unified interface for reading comic
// archives without extracting their complete contents to disk.
package archive

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
)

// Book defines the common interface implemented by comic archives.
// All page indexes are zero-based. Callers must close page streams
// after use and close the book when it is no longer required.
type Book interface {
	PageCount() int
	PageName(index int) (string, error)
	OpenPage(index int) (io.ReadCloser, error)
	Close() error
}

// DetectFormat identifies a comic archive using its binary signature.
//
// ZIP signatures return cbz, RAR4 and RAR5 signatures cbr, PDF headers pdf.
// The filename extension is deliberately ignored to support mislabeled
// archives. Returns an error for unreadable or unrecognized files.
func DetectFormat(filename string) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()

	return detectVerifiedFormat(file)
}

func detectVerifiedFormat(file *os.File) (string, error) {
	var header [1024]byte

	n, err := file.ReadAt(header[:], 0)

	if err != nil && err != io.EOF {
		return "", err
	}

	data := header[:n]

	switch {
	case bytes.HasPrefix(data, []byte{0x50, 0x4b, 0x03, 0x04}),
		bytes.HasPrefix(data, []byte{0x50, 0x4b, 0x05, 0x06}),
		bytes.HasPrefix(data, []byte{0x50, 0x4b, 0x07, 0x08}):
		return "cbz", nil

	case bytes.HasPrefix(data, []byte{0x52, 0x61, 0x72, 0x21, 0x1a, 0x07, 0x00}),
		bytes.HasPrefix(data, []byte{0x52, 0x61, 0x72, 0x21, 0x1a, 0x07, 0x01, 0x00}):
		return "cbr", nil

	// PDF readers accept a header within the first 1024 bytes.
	case bytes.Contains(data, []byte("%PDF-")):
		return "pdf", nil

	default:
		return "", fmt.Errorf("unrecognized archive signature")
	}
}

// Open detects the archive format and initializes the appropriate reader.
// The returned Book provides indexed access to individual comic pages.
// The caller is responsible for closing the book.
func Open(filename string) (Book, error) {
	format, err := DetectFormat(filename)
	if err != nil {
		return nil, err
	}

	switch format {
	case "cbz":
		return OpenCBZ(filename)
	case "cbr":
		return OpenCBR(filename)
	case "pdf":
		file, err := os.Open(filename)
		if err != nil {
			return nil, err
		}
		return OpenPDFFile(file)
	default:
		return nil, fmt.Errorf("unsupported archive format")
	}
}

// IsSupported reports whether a format name is supported by the
// archive engine. Format names are compared case-insensitively.
func IsSupported(format string) bool {
	switch strings.ToLower(format) {
	case "cbz", "cbr", "pdf":
		return true
	default:
		return false
	}
}

// Compile-time checks ensure all readers implement Book.
var _ Book = (*PDF)(nil)
var _ Book = (*CBZ)(nil)
var _ Book = (*CBR)(nil)
