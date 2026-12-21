package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestZIPSecurityValidArchive(t *testing.T) {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)

	page, err := writer.Create("001.jpg")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := page.Write([]byte("test page")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(t.TempDir(), "valid.cbz")

	if err := os.WriteFile(filename, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	book, err := OpenCBZ(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()

	if book.PageCount() != 1 {
		t.Fatal("Wrong page count")
	}

	stream, err := book.OpenPage(0)
	if err != nil {
		t.Fatal(err)
	}
	stream.Close()

	t.Log("Ordinary archive opening and page access preserved.")
}

func TestZIPSecurityEntryLimit(t *testing.T) {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)

	for i := 0; i <= MaxZIPEntries; i++ {
		if _, err := writer.CreateHeader(&zip.FileHeader{
			Name:   fmt.Sprintf("metadata/%05d.txt", i),
			Method: zip.Store,
		}); err != nil {
			t.Fatal(err)
		}
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	filename := filepath.Join(t.TempDir(), "oversized.cbz")

	if err := os.WriteFile(filename, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := OpenCBZ(filename); !errors.Is(err, ErrZIPEntryLimit) {
		t.Fatalf("Reader limit failed: %v", err)
	}

	if _, err := ReadComicInfo(filename); !errors.Is(err, ErrZIPEntryLimit) {
		t.Fatalf("Metadata limit failed: %v", err)
	}

	if _, err := VerifyArchivePageOrder(
		context.Background(), filename, nil,
	); !errors.Is(err, ErrZIPEntryLimit) {
		t.Fatalf("Page order limit failed: %v", err)
	}

	// Verify actual entry enumeration independently
	// of the declared count.
	altered := append([]byte(nil), data.Bytes()...)
	end := altered[len(altered)-22:]

	binary.LittleEndian.PutUint16(end[8:10], 1)
	binary.LittleEndian.PutUint16(end[10:12], 1)

	if err := os.WriteFile(filename, altered, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := openBoundedZIP(filename); !errors.Is(err, ErrZIPEntryLimit) {
		t.Fatalf("False entry count bypassed limit: %v", err)
	}

	t.Log("All three archive paths enforce entry limits.")
	t.Log("Incorrect declared entry count rejected.")
}

func TestZIPSecurityZIP64(t *testing.T) {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)

	if _, err := writer.Create("001.jpg"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	original := data.Bytes()
	end := append([]byte(nil), original[len(original)-22:]...)
	position := len(original) - 22
	le := binary.LittleEndian

	var record [56]byte
	le.PutUint32(record[:4], 0x06064b50)
	le.PutUint64(record[4:12], 44)
	le.PutUint16(record[12:14], 45)
	le.PutUint16(record[14:16], 45)
	le.PutUint64(record[24:32], 1)
	le.PutUint64(record[32:40], 1)
	le.PutUint64(record[40:48], uint64(le.Uint32(end[12:16])))
	le.PutUint64(record[48:56], uint64(le.Uint32(end[16:20])))

	var locator [20]byte
	le.PutUint32(locator[:4], 0x07064b50)
	le.PutUint64(locator[8:16], uint64(position))
	le.PutUint32(locator[16:20], 1)

	le.PutUint16(end[8:10], 0xffff)
	le.PutUint16(end[10:12], 0xffff)
	le.PutUint32(end[12:16], 0xffffffff)
	le.PutUint32(end[16:20], 0xffffffff)

	var result bytes.Buffer
	result.Write(original[:position])
	result.Write(record[:])
	result.Write(locator[:])
	result.Write(end)

	filename := filepath.Join(t.TempDir(), "zip64.cbz")

	if err := os.WriteFile(filename, result.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}

	book, err := OpenCBZ(filename)
	if err != nil {
		t.Fatalf("ZIP64 rejected: %v", err)
	}
	defer book.Close()

	if book.PageCount() != 1 {
		t.Fatal("Wrong ZIP64 page count")
	}

	t.Log("Standard single-volume ZIP64 supported.")
}

func TestZIPSecurityOptionalZIP64(t *testing.T) {
	var data bytes.Buffer
	writer := zip.NewWriter(&data)

	page, err := writer.Create("001.jpg")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := page.Write([]byte("test page")); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	original := data.Bytes()
	position := len(original) - 22
	end := append([]byte(nil), original[position:]...)
	le := binary.LittleEndian

	var record [56]byte
	le.PutUint32(record[:4], 0x06064b50)
	le.PutUint64(record[4:12], 44)
	le.PutUint16(record[12:14], 45)
	le.PutUint16(record[14:16], 45)
	le.PutUint64(record[24:32], 1)
	le.PutUint64(record[32:40], 1)
	le.PutUint64(record[40:48], uint64(le.Uint32(end[12:16])))
	le.PutUint64(record[48:56], uint64(le.Uint32(end[16:20])))

	var locator [20]byte
	le.PutUint32(locator[:4], 0x07064b50)
	le.PutUint64(locator[8:16], uint64(position))
	le.PutUint32(locator[16:20], 1)

	// Preserve ordinary legacy fields, reproducing
	// the optional ZIP64 layout found in production.
	var result bytes.Buffer
	result.Write(original[:position])
	result.Write(record[:])
	result.Write(locator[:])
	result.Write(end)

	fixture := result.Bytes()

	tests := []struct {
		name   string
		mutate func([]byte)
		valid  bool
	}{
		{
			name:  "optional ZIP64 accepted",
			valid: true,
		},
		{
			name: "conflicting entry count",
			mutate: func(b []byte) {
				le.PutUint64(b[position+24:], 2)
				le.PutUint64(b[position+32:], 2)
			},
		},
		{
			name: "conflicting directory length",
			mutate: func(b []byte) {
				le.PutUint64(b[position+40:], 1)
			},
		},
		{
			name: "conflicting directory offset",
			mutate: func(b []byte) {
				le.PutUint64(b[position+48:], 0)
			},
		},
		{
			name: "invalid locator",
			mutate: func(b []byte) {
				le.PutUint64(b[position+64:], 0)
			},
		},
		{
			name: "multiple disks",
			mutate: func(b []byte) {
				le.PutUint32(b[position+72:], 2)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			contents := append([]byte(nil), fixture...)

			if tc.mutate != nil {
				tc.mutate(contents)
			}

			filename := filepath.Join(t.TempDir(), "optional.cbz")
			if err := os.WriteFile(filename, contents, 0600); err != nil {
				t.Fatal(err)
			}

			book, err := OpenCBZ(filename)

			if !tc.valid {
				if err == nil {
					book.Close()
					t.Fatal("Malformed ZIP64 archive accepted")
				}
				if !errors.Is(err, zip.ErrFormat) {
					t.Fatalf("Unexpected rejection: %v", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("Optional ZIP64 rejected: %v", err)
			}
			defer book.Close()

			if book.PageCount() != 1 {
				t.Fatal("Incorrect page count")
			}

			stream, err := book.OpenPage(0)
			if err != nil {
				t.Fatal(err)
			}
			defer stream.Close()

			var decoded bytes.Buffer
			if _, err := decoded.ReadFrom(stream); err != nil {
				t.Fatal(err)
			}

			if decoded.String() != "test page" {
				t.Fatal("Incorrect page contents")
			}
		})
	}
}

func TestZIPSecurityTrailingData(t *testing.T) {
	for trailing, valid := range map[string]bool{
		"\r\n":     true,
		"\r\n\r\n": true,
		"\r\nPK":   false,
		"x":        false,
	} {
		var data bytes.Buffer
		writer := zip.NewWriter(&data)

		page, err := writer.Create("001.jpg")
		if err != nil {
			t.Fatal(err)
		}
		page.Write([]byte("test page"))

		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		data.WriteString(trailing)

		filename := filepath.Join(t.TempDir(), "comic.cbr")
		if err := os.WriteFile(filename, data.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}

		book, err := Open(filename)
		if (err == nil) != valid {
			t.Fatalf("%q: valid %t, got %v", trailing, valid, err)
		}
		if err != nil {
			continue
		}

		stream, err := book.OpenPage(0)
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(stream)
		stream.Close()
		book.Close()

		if err != nil || string(content) != "test page" {
			t.Fatalf("%q: page %q, %v", trailing, content, err)
		}
	}
}
