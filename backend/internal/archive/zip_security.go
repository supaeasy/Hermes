package archive

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

const MaxZIPEntries = 20000
const MaxZIPDirectoryBytes = 32 << 20

var ErrZIPEntryLimit = errors.New("ZIP archive entry limit exceeded")
var ErrZIPDirectoryLimit = errors.New("ZIP directory size limit exceeded")

type zipDirectory struct {
	offset uint64
	length uint64
	count  uint64
}

type boundedZIPReader struct {
	*zip.Reader
	file *os.File
}

func (r *boundedZIPReader) Close() error {
	return r.file.Close()
}

func inspectZIPDirectory(r io.ReaderAt, size int64) (zipDirectory, error) {
	var result zipDirectory

	if size < 22 {
		return result, zip.ErrFormat
	}

	tailSize := min(size, int64(65*1024))
	tail := make([]byte, int(tailSize))

	if _, err := r.ReadAt(tail, size-tailSize); err != nil {
		return result, err
	}

	le := binary.LittleEndian
	end := -1

	for i := len(tail) - 22; i >= 0; i-- {
		if le.Uint32(tail[i:i+4]) != 0x06054b50 {
			continue
		}

		finish := i + 22 + int(le.Uint16(tail[i+20:i+22]))

		// Some downloads end with an extra line break.
		if finish > len(tail) ||
			len(bytes.Trim(tail[finish:], "\r\n")) > 0 {
			// Reject ambiguous or unsupported end records.
			return result, zip.ErrFormat
		}

		end = i
		break
	}

	if end < 0 {
		return result, zip.ErrFormat
	}

	e := tail[end : end+22]
	endOffset := uint64(size - tailSize + int64(end))

	if le.Uint16(e[4:6]) != 0 ||
		le.Uint16(e[6:8]) != 0 {
		return result, zip.ErrFormat
	}

	diskCount := uint64(le.Uint16(e[8:10]))
	count := uint64(le.Uint16(e[10:12]))
	length := uint64(le.Uint32(e[12:16]))
	offset := uint64(le.Uint32(e[16:20]))

	if diskCount != count {
		return result, zip.ErrFormat
	}

	// ZIP64 records may exist even when legacy fields fit.
	requiresZIP64 := count == 0xffff ||
		length == 0xffffffff ||
		offset == 0xffffffff

	hasZIP64Locator := false

	if endOffset >= 20 {
		var signature [4]byte

		if _, err := r.ReadAt(signature[:], int64(endOffset-20)); err != nil {
			return result, err
		}

		hasZIP64Locator = le.Uint32(signature[:]) == 0x07064b50
	}

	if requiresZIP64 || hasZIP64Locator {

		if endOffset < 76 {
			return result, zip.ErrFormat
		}

		var locator [20]byte

		if _, err := r.ReadAt(
			locator[:], int64(endOffset-20),
		); err != nil {
			return result, err
		}

		if le.Uint32(locator[:4]) != 0x07064b50 ||
			le.Uint32(locator[4:8]) != 0 ||
			le.Uint32(locator[16:20]) != 1 {
			return result, zip.ErrFormat
		}

		position := le.Uint64(locator[8:16])

		if position > endOffset-76 {
			return result, zip.ErrFormat
		}

		var record [56]byte

		if _, err := r.ReadAt(
			record[:], int64(position),
		); err != nil {
			return result, err
		}

		if le.Uint32(record[:4]) != 0x06064b50 ||
			le.Uint64(record[4:12]) != 44 ||
			position != endOffset-76 ||
			le.Uint32(record[16:20]) != 0 ||
			le.Uint32(record[20:24]) != 0 {
			return result, zip.ErrFormat
		}

		actualCount := le.Uint64(record[32:40])
		actualLength := le.Uint64(record[40:48])
		actualOffset := le.Uint64(record[48:56])

		if le.Uint64(record[24:32]) != actualCount ||
			(count != 0xffff && count != actualCount) ||
			(length != 0xffffffff && length != actualLength) ||
			(offset != 0xffffffff && offset != actualOffset) {
			return result, zip.ErrFormat
		}

		count = actualCount
		length = actualLength
		offset = actualOffset
		endOffset = position
	}

	if count > MaxZIPEntries {
		return result, ErrZIPEntryLimit
	}

	if length > MaxZIPDirectoryBytes {
		return result, ErrZIPDirectoryLimit
	}

	if offset > endOffset ||
		length != endOffset-offset ||
		count > length/46 {
		return result, zip.ErrFormat
	}

	return zipDirectory{offset, length, count}, nil
}

// Validate every actual directory record, independently
// of the archive-declared entry count.
func validateZIPRecords(data []byte, expected uint64) error {
	le := binary.LittleEndian
	count := uint64(0)

	for len(data) > 0 {
		if count >= MaxZIPEntries {
			return ErrZIPEntryLimit
		}

		if len(data) < 46 ||
			le.Uint32(data[:4]) != 0x02014b50 {
			return zip.ErrFormat
		}

		length := 46 +
			int(le.Uint16(data[28:30])) +
			int(le.Uint16(data[30:32])) +
			int(le.Uint16(data[32:34]))

		if length > len(data) {
			return zip.ErrFormat
		}

		data = data[length:]
		count++
	}

	if count != expected {
		return zip.ErrFormat
	}

	return nil
}

// During ZIP initialization, expose only a bounded metadata
// snapshot. Once initialized, page reads use the original file.
type zipInitSource struct {
	file     *os.File
	snapshot []byte
	base     int64
}

func (s *zipInitSource) ReadAt(p []byte, off int64) (int, error) {
	if s.snapshot == nil {
		return s.file.ReadAt(p, off)
	}

	if off < s.base || off-s.base >= int64(len(s.snapshot)) {
		return 0, io.EOF
	}

	n := copy(p, s.snapshot[int(off-s.base):])

	if n != len(p) {
		return n, io.EOF
	}

	return n, nil
}

func openBoundedZIP(filename string) (*boundedZIPReader, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}

	return openBoundedZIPFile(file)
}

// openBoundedZIPFile takes ownership of the opened file.
// It closes the file on failure and transfers ownership
// to the ZIP reader on success.
func openBoundedZIPFile(file *os.File) (*boundedZIPReader, error) {
	if file == nil {
		return nil, zip.ErrFormat
	}

	success := false
	defer func() {
		if !success {
			file.Close()
		}
	}()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}

	if !info.Mode().IsRegular() {
		return nil, zip.ErrFormat
	}

	directory, err := inspectZIPDirectory(file, info.Size())
	if err != nil {
		return nil, err
	}

	base := min(
		int64(directory.offset),
		max(int64(0), info.Size()-65*1024),
	)

	length := info.Size() - base

	if length > MaxZIPDirectoryBytes+128*1024 {
		return nil, ErrZIPDirectoryLimit
	}

	source := &zipInitSource{
		file:     file,
		base:     base,
		snapshot: make([]byte, int(length)),
	}

	if _, err := file.ReadAt(source.snapshot, base); err != nil {
		return nil, err
	}

	verified, err := inspectZIPDirectory(source, info.Size())
	if err != nil {
		return nil, err
	}

	if verified != directory {
		return nil, zip.ErrFormat
	}

	start := int(int64(directory.offset) - base)
	finish := start + int(directory.length)

	if err := validateZIPRecords(
		source.snapshot[start:finish],
		directory.count,
	); err != nil {
		return nil, err
	}

	reader, err := zip.NewReader(source, info.Size())
	if err != nil {
		return nil, err
	}

	if uint64(len(reader.File)) != directory.count {
		return nil, zip.ErrFormat
	}

	// Release temporary metadata after initialization.
	source.snapshot = nil

	success = true

	return &boundedZIPReader{
		Reader: reader,
		file:   file,
	}, nil
}
